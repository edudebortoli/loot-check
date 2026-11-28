// Package server exposes the localhost REST API and embedded UI (FR-9, ADR-1).
package server

import (
	"encoding/json"
	"net/http"

	"github.com/edudebortoli/loot-check/internal/parser"
	"github.com/edudebortoli/loot-check/internal/store"
	"github.com/edudebortoli/loot-check/internal/valuation"
	"github.com/edudebortoli/loot-check/web"
)

type Server struct {
	st     *store.Store
	engine *valuation.Engine
	// profile is swapped atomically when the user saves weights (FR-5).
	profile valuation.Profile
}

func New(st *store.Store, profile valuation.Profile) *Server {
	return &Server{st: st, engine: valuation.New(), profile: profile}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/evaluate", s.handleEvaluate)
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(http.FS(web.FS())).ServeHTTP(w, r)
	})
	return mux
}

type evaluateRequest struct {
	Text string `json:"text"`
}

type sessionView struct {
	Items      []store.SessionItem `json:"items"`
	Count      int                 `json:"count"`
	TotalValue float64             `json:"total_value"`
	Currency   string              `json:"currency"`
}

// handleEvaluate: paste → parse → weights verdict → session append (FR-1,
// FR-4, FR-11, AC-1, AC-11). Estimate stays null until fase 2 (Q-13).
func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	var req evaluateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON")
		return
	}
	item, err := parser.Parse(req.Text)
	if err != nil { // E-2: ITEM_UNPARSED, nunca crash
		writeErr(w, http.StatusBadRequest, "ITEM_UNPARSED")
		return
	}

	verdict := s.engine.Evaluate(item, s.profile) // v1: pesos only, sem estimate (Q-13)

	row, err := s.st.AppendSessionItem(store.SessionItem{
		Name:       item.Name,
		Base:       item.Base,
		Rarity:     string(item.Rarity),
		ILvl:       item.ILvl,
		Mods:       item.Mods,
		Decision:   verdict.Decision,
		Confidence: verdict.Confidence,
		Reasons:    verdict.Reasons,
		Source:     verdict.Source,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE_ERROR")
		return
	}
	if err := s.st.AddVerdict(row.ID, verdict.Decision, verdict.Confidence, verdict.Reasons); err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE_ERROR")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"item":    item,
		"verdict": verdict,
		"session": s.sessionView(),
	})
}

func (s *Server) handleSession(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.sessionView())
}

func (s *Server) sessionView() sessionView {
	items, err := s.st.ListSession()
	if err != nil || items == nil {
		items = []store.SessionItem{}
	}
	var total float64
	for _, it := range items {
		if it.EstimateLow != nil && it.EstimateHigh != nil {
			total += float64(*it.EstimateLow+*it.EstimateHigh) / 2
		}
	}
	return sessionView{Items: items, Count: len(items), TotalValue: total, Currency: "chaos"}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
