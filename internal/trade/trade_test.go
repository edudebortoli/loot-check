package trade

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "api", name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return b
}

// fakeAPI serve os fixtures de stats/search/fetch num backend local.
func fakeAPI(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/trade/data/stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(fixture(t, "stats.json"))
	})
	mux.HandleFunc("POST /api/trade/search/{league}", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(fixture(t, "search.json"))
	})
	mux.HandleFunc("GET /api/trade/fetch/{ids}", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(fixture(t, "fetch.json"))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func TestEstimatePercentilesWithDiscount(t *testing.T) {
	ts := fakeAPI(t)
	c := New("test")
	c.BaseURL = ts.URL

	low, high, n, err := c.Estimate(context.Background(), Spec{
		League: "Standard", Base: "Astral Plate",
		ModLines: []string{"+58 to maximum Life"},
	})
	if err != nil {
		t.Fatalf("Estimate: %v", err)
	}
	// chaos: 10,12,14,15,20 × 0.75 = 7.5,9,10.5,11.25,15 → p25=9, p75=11.25→11
	if low != 9 || high != 11 {
		t.Errorf("band = [%d,%d], want [9,11]", low, high)
	}
	if n != 5 { // divine excluído
		t.Errorf("n = %d, want 5 (só chaos)", n)
	}
}

func TestMatchStat(t *testing.T) {
	ts := fakeAPI(t)
	c := New("test")
	c.BaseURL = ts.URL
	idx, err := c.ensureStats(context.Background())
	if err != nil {
		t.Fatalf("ensureStats: %v", err)
	}
	id, val, ok := idx.match("+58 to maximum Life")
	if !ok || id != "explicit.stat_3299347043" || val != 58 {
		t.Errorf("match = %q, %v, %v", id, val, ok)
	}
	if _, _, ok := idx.match("garbage line without stats"); ok {
		t.Error("linha inválida não deve casar")
	}
}

func TestSpecHashStable(t *testing.T) {
	a := Spec{League: "Covens", Base: "Astral Plate", ModLines: []string{"+58 to maximum Life"}}
	b := Spec{League: "Covens", Base: "Astral Plate", ModLines: []string{"+58 to maximum Life"}}
	if a.Hash() != b.Hash() {
		t.Error("hash deve ser determinístico")
	}
	b.ModLines = append(b.ModLines, "+42% to Fire Resistance")
	if a.Hash() == b.Hash() {
		t.Error("mods diferentes devem mudar o hash (cache key)")
	}
}

func TestLimiterBackoffAndCeiling(t *testing.T) {
	l := newHostLimiter(4, 2)
	l.now = func() time.Time { return time.Now() }
	l.observe(0, true) // 429 / restricted
	if l.rate != 2 {
		t.Errorf("rate = %v, want 2 (teto só desce)", l.rate)
	}
	if !l.backoffUntil.After(time.Now()) {
		t.Error("backoff não aplicado")
	}
	l.observe(0, true)
	l.observe(0, true)
	l.observe(0, true)
	if l.rate < l.floor {
		t.Errorf("rate %v abaixo do piso %v", l.rate, l.floor)
	}
	l.observe(0, false) // resposta limpa: fails zerados, teto NUNCA sobe
	if l.fails != 0 {
		t.Errorf("fails = %d, want 0", l.fails)
	}
}

func TestLimiterParsesRateLimitHeaders(t *testing.T) {
	// state com restricted>0 ⇒ backoff (não confundir com a policy!)
	l := newHostLimiter(4, 2)
	resp := &http.Response{StatusCode: 200, Header: http.Header{
		"X-Rate-Limit-Ip-State": []string{"1:10:30"},
		"X-Rate-Limit-Ip":       []string{"5:10:60"},
	}}
	l.observeResponse(resp)
	if !l.backoffUntil.After(time.Now().Add(25 * time.Second)) {
		t.Errorf("backoff = %v, esperava ~30s do state", l.backoffUntil)
	}
	// policy calibra o teto: 5/10s × 0.7 = 0.35 rps (NFR-5)
	if l.rate > 0.351 {
		t.Errorf("rate = %v, queria calibrado ≤0.35", l.rate)
	}

	// policy sozinha (restricted=0 no state) NÃO pode gerar backoff
	l2 := newHostLimiter(4, 2)
	l2.observeResponse(&http.Response{StatusCode: 200, Header: http.Header{
		"X-Rate-Limit-Ip":       []string{"5:10:60"},
		"X-Rate-Limit-Ip-State": []string{"1:10:0"},
	}})
	if !l2.backoffUntil.IsZero() {
		t.Errorf("policy com state limpo não deve dar backoff: %v", l2.backoffUntil)
	}

	// header ilegível ⇒ fallback estático (ADR-3)
	l3 := newHostLimiter(4, 2)
	l3.observeResponse(&http.Response{StatusCode: 200, Header: http.Header{"X-Rate-Limit": []string{"formato-quebrado"}}})
	if !l3.backoffUntil.IsZero() || l3.rate != 4 {
		t.Errorf("fallback quebrou: backoff=%v rate=%v", l3.backoffUntil, l3.rate)
	}
}
