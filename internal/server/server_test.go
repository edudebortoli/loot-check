package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/edudebortoli/loot-check/internal/hotkey"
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
	srv := New(st, valuation.DefaultProfile(), Config{League: "Standard", Trade: tc})
	srv.SetGrabber(&fakeGrabber{state: hotkey.State{Status: hotkey.StatusActive, Combo: "CTRL+F"}})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// fakeGrabber implementa server.Grabber sem tocar no X (FR-14 nos testes).
type fakeGrabber struct{ state hotkey.State }

func (f *fakeGrabber) Set(combo string) error {
	f.state = hotkey.State{Status: hotkey.StatusActive, Combo: combo}
	return nil
}

func (f *fakeGrabber) State() hotkey.State { return f.state }

// shimClipboard coloca um wl-paste falso à frente do PATH (FR-13).
func shimClipboard(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wl-paste"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestQuickAddFromClipboard(t *testing.T) {
	dir := t.TempDir()
	item := fixtureText(t, "rare.txt")
	if err := os.WriteFile(filepath.Join(dir, "item.txt"), []byte(item), 0o644); err != nil {
		t.Fatal(err)
	}
	shimClipboard(t, `cat "`+filepath.Join(dir, `item.txt`)+`"`)
	ts := newTestServer(t, deadTrade(t))

	resp, err := http.Post(ts.URL+"/api/quick-add", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var out evalResp
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Item.Base != "Astral Plate" || out.Verdict.Decision != "PEGAR" {
		t.Errorf("quick-add: %+v", out)
	}
	if out.Session.Count != 1 {
		t.Errorf("session count = %d", out.Session.Count)
	}
}

// Ctrl+F sem item em hover: clipboard inalterada e igual à última → não
// duplica na pilha (CLIPBOARD_UNCHANGED).
func TestQuickAddUnchangedBlocked(t *testing.T) {
	dir := t.TempDir()
	item := fixtureText(t, "rare.txt")
	if err := os.WriteFile(filepath.Join(dir, "item.txt"), []byte(item), 0o644); err != nil {
		t.Fatal(err)
	}
	shimClipboard(t, `cat "`+filepath.Join(dir, `item.txt`)+`"`)
	ts := newTestServer(t, deadTrade(t))

	resp1, err := http.Post(ts.URL+"/api/quick-add", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("1º quick-add = %d, queria 200", resp1.StatusCode)
	}

	resp2, err := http.Post(ts.URL+"/api/quick-add", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("2º quick-add = %d, queria 400", resp2.StatusCode)
	}
	var e struct{ Error string }
	json.NewDecoder(resp2.Body).Decode(&e)
	if e.Error != "CLIPBOARD_UNCHANGED" {
		t.Errorf("error = %q", e.Error)
	}
}

func TestQuickAddClipboardDown(t *testing.T) {
	shimClipboard(t, "exit 1")
	ts := newTestServer(t, deadTrade(t))
	resp, err := http.Post(ts.URL+"/api/quick-add", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var e struct{ Error string }
	json.NewDecoder(resp.Body).Decode(&e)
	if e.Error != "CLIPBOARD_UNAVAILABLE" {
		t.Errorf("error = %q", e.Error)
	}
}

func TestWeightsEndpoints(t *testing.T) {
	ts := newTestServer(t, deadTrade(t))

	// perfil default
	resp, err := http.Get(ts.URL + "/api/weights")
	if err != nil {
		t.Fatal(err)
	}
	var p valuation.Profile
	json.NewDecoder(resp.Body).Decode(&p)
	resp.Body.Close()
	if p.Name != "default" || p.ModWeights["# to maximum Life"] != 30 {
		t.Fatalf("perfil default = %+v", p)
	}

	// editar o peso do life (30 → 40) e salvar
	p.ModWeights["# to maximum Life"] = 40
	body, _ := json.Marshal(p)
	resp2, err := http.Post(ts.URL+"/api/weights", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("POST status = %d", resp2.StatusCode)
	}

	// reflete no GET…
	resp3, _ := http.Get(ts.URL + "/api/weights")
	var p2 valuation.Profile
	json.NewDecoder(resp3.Body).Decode(&p2)
	resp3.Body.Close()
	if p2.ModWeights["# to maximum Life"] != 40 {
		t.Errorf("GET após salvar = %v, queria 40", p2.ModWeights["# to maximum Life"])
	}

	// …e na próxima avaliação (AC-5): score do rare.txt sobe 79 → 89
	item := fixtureText(t, "rare.txt")
	resp4 := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": item})
	var out struct {
		Verdict struct {
			Score float64 `json:"score"`
		} `json:"verdict"`
	}
	json.NewDecoder(resp4.Body).Decode(&out)
	if out.Verdict.Score != 89 {
		t.Errorf("score = %v, queria 89 (life 40 + demais)", out.Verdict.Score)
	}
}

func TestSessionEventsSSE(t *testing.T) {
	ts := newTestServer(t, deadTrade(t))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024) // sessão grande não estoura
	// SSE separa eventos por linha em branco — lê a próxima linha "data: "
	nextData := func() string {
		for scanner.Scan() {
			if l := scanner.Text(); strings.HasPrefix(l, "data: ") {
				return l
			}
		}
		return ""
	}

	// snapshot inicial
	if line := nextData(); line == "" {
		t.Fatal("sem snapshot na conexão")
	}

	// mutação → o servidor empurra o estado novo
	item := fixtureText(t, "unique.txt")
	resp2 := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": item})
	resp2.Body.Close()
	ev := nextData()
	if ev == "" {
		t.Fatal("sem evento após evaluate")
	}
	if !strings.Contains(ev, "Headhunter") {
		t.Errorf("evento = %q, esperava o item novo", ev)
	}
}

func TestShortcutEndpoints(t *testing.T) {
	ts := newTestServer(t, deadTrade(t))

	// estado inicial do grabber fake
	resp, err := http.Get(ts.URL + "/api/shortcut")
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Status string `json:"status"`
		Combo  string `json:"combo"`
	}
	json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if st.Status != "active" || st.Combo != "CTRL+F" {
		t.Errorf("estado inicial = %+v", st)
	}

	// troca (AC-13): combo novo canonicalizado
	b, _ := json.Marshal(map[string]string{"combo": "ctrl+g"})
	resp2, err := http.Post(ts.URL+"/api/shortcut", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("POST status = %d", resp2.StatusCode)
	}
	var st2 struct {
		Combo string `json:"combo"`
	}
	json.NewDecoder(resp2.Body).Decode(&st2)
	if st2.Combo != "CTRL+G" {
		t.Errorf("combo = %q, queria CTRL+G", st2.Combo)
	}

	// combo inválido (sem modificador)
	b2, _ := json.Marshal(map[string]string{"combo": "f"})
	resp3, err := http.Post(ts.URL+"/api/shortcut", "application/json", bytes.NewReader(b2))
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusBadRequest {
		t.Errorf("combo sem modificador: status = %d", resp3.StatusCode)
	}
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
