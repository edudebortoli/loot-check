package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/edudebortoli/loot-check/internal/store"
	"github.com/edudebortoli/loot-check/internal/trade"
	"github.com/edudebortoli/loot-check/internal/valuation"
)

func fakeTrade(t *testing.T) *trade.Client {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "api", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/trade/data/stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(read("stats.json"))
	})
	mux.HandleFunc("POST /api/trade/search/{league}", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(read("search.json"))
	})
	mux.HandleFunc("GET /api/trade/fetch/{ids}", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(read("fetch.json"))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	c := trade.New("test")
	c.BaseURL = ts.URL
	return c
}

func deadTrade(t *testing.T) *trade.Client {
	t.Helper()
	c := trade.New("test")
	c.BaseURL = "http://127.0.0.1:1" // porta fechada → mercado indisponível
	return c
}

func newTestServer(t *testing.T, tc *trade.Client) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	ts := httptest.NewServer(New(st, valuation.DefaultProfile(),
		Config{League: "Standard", Trade: tc}).Handler())
	t.Cleanup(ts.Close)
	return ts
}

func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func fixtureText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "items", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type evalResp struct {
	Item struct {
		Base string `json:"base"`
	} `json:"item"`
	Verdict struct {
		Decision   string    `json:"decision"`
		Confidence float64   `json:"confidence"`
		Score      float64   `json:"score"`
		Source     string    `json:"source"`
		Estimate   *struct{} `json:"estimate"`
		Reasons    []string  `json:"reasons"`
	} `json:"verdict"`
	Session struct {
		Count      int     `json:"count"`
		TotalValue float64 `json:"total_value"`
	} `json:"session"`
}

func TestEvaluateWithMarket(t *testing.T) {
	ts := newTestServer(t, fakeTrade(t))
	resp := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": fixtureText(t, "rare.txt")})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var out evalResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Item.Base != "Astral Plate" || out.Verdict.Decision != "PEGAR" {
		t.Errorf("item=%q verdict=%+v", out.Item.Base, out.Verdict)
	}
	if out.Verdict.Estimate == nil {
		t.Fatal("estimate nula com mercado disponível")
	}
	if out.Verdict.Source != "trade" {
		t.Errorf("source = %q, want trade", out.Verdict.Source)
	}
	if out.Verdict.Confidence != 0.9 {
		t.Errorf("confidence = %v, want 0.9", out.Verdict.Confidence)
	}
	if out.Session.Count != 1 || out.Session.TotalValue != 10 { // (9+11)/2
		t.Errorf("session = count %d total %v", out.Session.Count, out.Session.TotalValue)
	}
}

func TestEvaluateWeightsOnlyWhenMarketDown(t *testing.T) {
	ts := newTestServer(t, deadTrade(t))
	resp := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": fixtureText(t, "rare.txt")})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var out evalResp
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Verdict.Estimate != nil {
		t.Error("sem mercado não pode haver estimate (Q-13)")
	}
	if out.Verdict.Source != "weights" {
		t.Errorf("source = %q", out.Verdict.Source)
	}
	found := false
	for _, r := range out.Verdict.Reasons {
		if r == "sem mercado: veredito só pelos pesos" {
			found = true
		}
	}
	if !found {
		t.Errorf("reasons = %v, esperava razão de mercado indisponível", out.Verdict.Reasons)
	}
}

func TestEvaluateGarbageIs400(t *testing.T) {
	ts := newTestServer(t, deadTrade(t))
	resp := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": "not an item"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&e)
	if e.Error != "ITEM_UNPARSED" {
		t.Errorf("error = %q", e.Error)
	}
}

func TestSessionAndIndex(t *testing.T) {
	ts := newTestServer(t, fakeTrade(t))
	postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": fixtureText(t, "unique.txt")})

	resp, err := http.Get(ts.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var view struct {
		Count int `json:"count"`
		Items []struct {
			Decision string `json:"decision"`
			Name     string `json:"name"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if view.Count != 1 || view.Items[0].Name != "Headhunter" || view.Items[0].Decision == "" {
		t.Errorf("view = %+v", view)
	}

	idx, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Body.Close()
	buf := make([]byte, 64)
	idx.Body.Read(buf)
	if !bytes.Contains(buf, []byte("<!DOCTYPE html>")) {
		t.Errorf("index não servido: %q", buf)
	}
}
