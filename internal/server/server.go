// Package server exposes the localhost REST API and embedded UI (FR-9, ADR-1).
package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/edudebortoli/loot-check/internal/parser"
	"github.com/edudebortoli/loot-check/internal/store"
	"github.com/edudebortoli/loot-check/internal/trade"
	"github.com/edudebortoli/loot-check/internal/valuation"
	"github.com/edudebortoli/loot-check/web"
)

const (
	// marketTimeout keeps the verdict inside NFR-1 (< 5 s p95) even when the
	// trade API is slow: over budget ⇒ weights-only (Q-13), never a hang.
	marketTimeout = 4 * time.Second
	// quoteTTL: comparables cache (Q-12: 30 min).
	quoteTTL = 30 * time.Minute
)

type Config struct {
	League string
	Trade  *trade.Client
}

type Server struct {
	st     *store.Store
	engine *valuation.Engine
	cfg    Config
	// profile is swapped atomically when the user saves weights (FR-5).
	profile valuation.Profile
}

func New(st *store.Store, profile valuation.Profile, cfg Config) *Server {
	s := &Server{st: st, engine: valuation.New(), cfg: cfg, profile: profile}
	if cfg.Trade != nil {
		go cfg.Trade.Warmup(context.Background()) // first paste shouldn't pay the stats fetch
	}
	return s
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

// handleEvaluate: paste → parse → weights verdict → market (FR-3, ADR-5) →
// session append (FR-1, FR-11, AC-1, AC-11). Any market failure degrades to
// weights-only with an explicit reason (Q-13, E-1).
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

	verdict := s.engine.Evaluate(item, s.profile)
	verdict = s.applyMarket(item, verdict)

	var estLow, estHigh *int
	if verdict.Estimate != nil {
		low, high := verdict.Estimate.Low, verdict.Estimate.High
		estLow, estHigh = &low, &high
	}

	row, err := s.st.AppendSessionItem(store.SessionItem{
		Name:         item.Name,
		Base:         item.Base,
		Rarity:       string(item.Rarity),
		ILvl:         item.ILvl,
		Mods:         item.Mods,
		Decision:     verdict.Decision,
		Confidence:   verdict.Confidence,
		Reasons:      verdict.Reasons,
		EstimateLow:  estLow,
		EstimateHigh: estHigh,
		Source:       verdict.Source,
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

// applyMarket: quote cache → trade estimate → calibração → divergência
// (FR-3b, FR-10, ADR-5). Tudo em best-effort: falha ⇒ veredito só pelos pesos.
func (s *Server) applyMarket(item parser.Item, verdict valuation.Verdict) valuation.Verdict {
	spec, ok := s.buildSpec(item, verdict)
	if !ok || s.cfg.Trade == nil {
		return verdict
	}
	hash := spec.Hash()

	// cache fresco (Q-12: 30 min)
	if q, err := s.st.GetQuote(hash); err == nil && q != nil {
		if fetched, err := time.Parse(time.RFC3339, q.FetchedAt); err == nil && time.Since(fetched) < quoteTTL {
			verdict = valuation.ApplyMarket(verdict, valuation.Estimate{Low: q.PriceLow, High: q.PriceHigh, Currency: q.Currency})
			return s.maybeFlag(item, verdict)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), marketTimeout)
	defer cancel()
	low, high, _, err := s.cfg.Trade.Estimate(ctx, spec)
	if err != nil {
		log.Printf("market (%s %q): %v — weights-only", spec.League, spec.Name+spec.Base, err)
		verdict.Reasons = append(verdict.Reasons, "sem mercado: veredito só pelos pesos")
		return verdict
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.st.SaveQuote(store.QueryQuote{
		QueryHash: hash, Source: "trade", PriceLow: low, PriceHigh: high,
		Currency: "chaos", FetchedAt: now,
	}); err != nil {
		log.Printf("save quote: %v", err)
	}
	_ = s.st.AddCalibrationSample(item.Base, verdict.Score, float64(low), float64(high))

	verdict = valuation.ApplyMarket(verdict, valuation.Estimate{Low: low, High: high, Currency: "chaos"})
	return s.maybeFlag(item, verdict)
}

// maybeFlag compares market vs the weights-predicted band once the
// calibration has enough samples (FR-10).
func (s *Server) maybeFlag(item parser.Item, verdict valuation.Verdict) valuation.Verdict {
	samples, err := s.st.CalibrationSamples(item.Base)
	if err != nil || len(samples) < 3 {
		return verdict
	}
	low, high, ok := valuation.Predict(samples, verdict.Score)
	if !ok {
		return verdict
	}
	return valuation.ApplyDivergence(verdict, low, high)
}

// buildSpec: uniques pesquisam por nome; rares/mágicos por base + os mods de
// maior peso (FR-3a decide relevância — os mesmos patterns viram query).
func (s *Server) buildSpec(item parser.Item, verdict valuation.Verdict) (trade.Spec, bool) {
	switch item.Rarity {
	case parser.RarityUnique:
		if item.Name == "" {
			return trade.Spec{}, false
		}
		// name + type juntos: name sozinho com status online voltou 1 id
		// (live 2026-11-27); sem status, name+type devolve 100.
		return trade.Spec{League: s.cfg.League, Name: item.Name, Base: item.Base}, true
	case parser.RarityRare, parser.RarityMagic:
		if item.Base == "" {
			return trade.Spec{}, false
		}
		mods := s.engine.RelevantMods(item, s.profile, 4)
		if len(mods) == 0 {
			return trade.Spec{}, false // nenhum mod com peso ⇒ semComparable útil
		}
		return trade.Spec{League: s.cfg.League, Base: item.Base, ModLines: mods}, true
	}
	return trade.Spec{}, false // Normal: sem mods, sem unique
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
