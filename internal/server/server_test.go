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
	"github.com/edudebortoli/loot-check/internal/valuation"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	ts := httptest.NewServer(New(st, valuation.DefaultProfile()).Handler())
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

func TestEvaluateEndpoint(t *testing.T) {
	ts := newTestServer(t)
	itemText, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "items", "rare.txt"))
	if err != nil {
		t.Fatal(err)
	}

	resp := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": string(itemText)})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var out struct {
		Item struct {
			Base string `json:"base"`
		} `json:"item"`
		Verdict struct {
			Decision string    `json:"decision"`
			Score    float64   `json:"score"`
			Estimate *struct{} `json:"estimate"`
		} `json:"verdict"`
		Session struct {
			Count int `json:"count"`
		} `json:"session"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Item.Base != "Astral Plate" || out.Verdict.Decision != "PEGAR" {
		t.Errorf("got item=%q verdict=%+v", out.Item.Base, out.Verdict)
	}
	if out.Verdict.Estimate != nil {
		t.Errorf("estimate deve ser null (Q-13): %v", out.Verdict.Estimate)
	}
	if out.Session.Count != 1 {
		t.Errorf("session count = %d", out.Session.Count)
	}
}

func TestEvaluateGarbageIs400(t *testing.T) {
	ts := newTestServer(t)
	resp := postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": "not an item"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&e)
	if e.Error != "ITEM_UNPARSED" {
		t.Errorf("error = %q, want ITEM_UNPARSED", e.Error)
	}
}

func TestSessionEndpoint(t *testing.T) {
	ts := newTestServer(t)
	itemText, _ := os.ReadFile(filepath.Join("..", "..", "fixtures", "items", "unique.txt"))
	postJSON(t, ts.URL+"/api/evaluate", map[string]string{"text": string(itemText)})

	resp, err := http.Get(ts.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var view struct {
		Count      int     `json:"count"`
		TotalValue float64 `json:"total_value"`
		Currency   string  `json:"currency"`
		Items      []struct {
			Decision string `json:"decision"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if view.Count != 1 || view.Currency != "chaos" {
		t.Errorf("view = %+v", view)
	}
	if len(view.Items) != 1 || view.Items[0].Decision == "" {
		t.Errorf("items = %+v", view.Items)
	}
}

func TestIndexServed(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	buf := make([]byte, 64)
	resp.Body.Read(buf)
	if !bytes.Contains(buf, []byte("<!DOCTYPE html>")) {
		t.Errorf("index.html não servido: %q", buf)
	}
}
