// Package server exposes the localhost REST API and embedded UI (FR-9, ADR-1).
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/edudebortoli/loot-check/internal/clipboard"
	"github.com/edudebortoli/loot-check/internal/hotkey"
	"github.com/edudebortoli/loot-check/internal/parser"
	"github.com/edudebortoli/loot-check/internal/store"
	"github.com/edudebortoli/loot-check/internal/trade"
	"github.com/edudebortoli/loot-check/internal/valuation"
	"github.com/edudebortoli/loot-check/web"
)

const (
	// marketTimeout keeps the interactive verdict inside NFR-1 (< 5 s p95):
	// over budget ⇒ weights-only (Q-13), never a hang.
	marketTimeout = 4 * time.Second
	// quickAddMarketTimeout: no quick-add ninguém espera a resposta — o
	// jogador está no jogo, então o mercado pode ficar até 15 s (necessário
	// com o limiter calibrado a ~0.35 rps; adds em rajada ficavam sem valor).
	quickAddMarketTimeout = 15 * time.Second
	// quoteTTL: comparables cache (Q-12: 30 min).
	quoteTTL = 30 * time.Minute
)

var errStore = errors.New("STORE_ERROR")

// errNoNewCopy: o auto-copy não trouxe nada novo (Ctrl+F sem item em hover
// re-enviaria o item anterior para a pilha).
var errNoNewCopy = errors.New("sem item novo na clipboard")

type Config struct {
	League string
	Trade  *trade.Client
}

// Grabber é o que o server precisa do atalho global (FR-13/FR-14, ADR-7);
// implementado por hotkey.Grabber e por fakes nos testes.
type Grabber interface {
	Set(combo string) error
	State() hotkey.State
}

type Server struct {
	st     *store.Store
	engine *valuation.Engine
	cfg    Config
	// profile é trocado sob lock quando o usuário salva pesos (FR-5) —
	// lido também pelas goroutines do quick-add.
	profileMu sync.RWMutex
	profile   valuation.Profile
	grabber   Grabber
	hub       *sseHub
	// lastQuickAdd: conteúdo já enviado p/ a pilha — detecta Ctrl+F sem
	// item em hover (clipboard inalterada) e evita duplicar.
	qaMu         sync.Mutex
	lastQuickAdd string
}

func New(st *store.Store, profile valuation.Profile, cfg Config) *Server {
	s := &Server{st: st, engine: valuation.New(), cfg: cfg, profile: profile, hub: newSSEHub()}
	if cfg.Trade != nil {
		go cfg.Trade.Warmup(context.Background()) // first paste shouldn't pay the stats fetch
	}
	return s
}

func (s *Server) SetGrabber(g Grabber) { s.grabber = g }

// get/setProfile: o perfil é lido no caminho de avaliação (HTTP + goroutine
// do hotkey) e escrito pelo POST /api/weights (FR-5).
func (s *Server) getProfile() valuation.Profile {
	s.profileMu.RLock()
	defer s.profileMu.RUnlock()
	return s.profile
}

func (s *Server) setProfile(p valuation.Profile) {
	s.profileMu.Lock()
	s.profile = p
	s.profileMu.Unlock()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/evaluate", s.handleEvaluate)
	mux.HandleFunc("POST /api/quick-add", s.handleQuickAdd)
	mux.HandleFunc("GET /api/shortcut", s.handleShortcutGet)
	mux.HandleFunc("POST /api/shortcut", s.handleShortcutPost)
	mux.HandleFunc("GET /api/weights", s.handleWeightsGet)
	mux.HandleFunc("POST /api/weights", s.handleWeightsPost)
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("GET /", http.FileServer(http.FS(web.FS())))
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

// evaluateText é o pipeline comum entre a colagem e o quick-add (FR-13):
// parse → veredito por pesos → mercado (ADR-5) → append na sessão (FR-11).
func (s *Server) evaluateText(text string, mktTimeout time.Duration) (parser.Item, valuation.Verdict, error) {
	item, err := parser.Parse(text)
	if err != nil { // E-2: ITEM_UNPARSED, nunca crash
		return parser.Item{}, valuation.Verdict{}, err
	}
	verdict := s.applyMarket(item, s.engine.Evaluate(item, s.getProfile()), mktTimeout)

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
		return parser.Item{}, valuation.Verdict{}, errStore
	}
	if err := s.st.AddVerdict(row.ID, verdict.Decision, verdict.Confidence, verdict.Reasons); err != nil {
		return parser.Item{}, valuation.Verdict{}, errStore
	}
	// push: toda mutação da sessão vira um evento SSE (FR-11, sem polling)
	if msg, err := json.Marshal(s.sessionView()); err == nil {
		s.hub.broadcast(string(msg))
	}
	return item, verdict, nil
}

// handleEvaluate: POST /api/evaluate com o texto colado (FR-1, AC-1).
func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	var req evaluateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON")
		return
	}
	item, verdict, err := s.evaluateText(req.Text, marketTimeout)
	if err != nil {
		writeEvalErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"item": item, "verdict": verdict, "session": s.sessionView(),
	})
}

// handleQuickAdd: POST /api/quick-add lê a clipboard e roda o mesmo pipeline
// (FR-13, AC-12) — o que o atalho global chama.
func (s *Server) handleQuickAdd(w http.ResponseWriter, _ *http.Request) {
	item, verdict, err := s.quickAdd()
	if err != nil {
		switch {
		case errors.Is(err, clipboard.ErrEmpty):
			writeErr(w, http.StatusBadRequest, "CLIPBOARD_EMPTY")
		case errors.Is(err, errNoNewCopy):
			writeErr(w, http.StatusBadRequest, "CLIPBOARD_UNCHANGED")
		case errors.Is(err, clipboard.ErrUnavailable):
			writeErr(w, http.StatusBadRequest, "CLIPBOARD_UNAVAILABLE")
		case errors.Is(err, parser.ErrUnparsed):
			writeErr(w, http.StatusBadRequest, "ITEM_UNPARSED")
		default:
			writeErr(w, http.StatusInternalServerError, "STORE_ERROR")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"item": item, "verdict": verdict, "session": s.sessionView(),
	})
}

// HandleHotkey é o callback do grab (FR-13): mesmo caminho do quick-add,
// feedback por notificação em vez de resposta HTTP. Roda em goroutine para
// o loop de eventos do X nunca bloquear (o mercado pode demorar até 15 s).
func (s *Server) HandleHotkey() {
	go func() {
		item, verdict, err := s.quickAdd()
		if err != nil {
			log.Printf("quick-add: %v", err)
			notifyMsg("Loot Check", humanErr(err)) // feedback mesmo em erro
			return
		}
		log.Printf("quick-add: %s %s → %s", item.Rarity, itemLabel(item), verdict.Decision)
		notify(item, verdict)
	}()
}

func (s *Server) quickAdd() (parser.Item, valuation.Verdict, error) {
	// UX (2026-11-28): só Ctrl+F — o APP manda o Ctrl+C no jogo antes
	// (macro manual de uma ação, dentro das regras da GGG). O debounce do
	// grab (500 ms) impede loop caso o usuário escolha CTRL+C como atalho.
	baseline, _ := clipboard.Read() // melhor esforço: pode estar vazia
	if err := hotkey.SendChord("CTRL+C"); err != nil {
		log.Printf("auto-copy: %v", err) // segue: talvez a clipboard já tenha o item
	} else {
		time.Sleep(80 * time.Millisecond) // dá tempo do jogo processar
	}
	text, err := clipboard.WaitForChange(baseline, 800*time.Millisecond)
	if err != nil {
		return parser.Item{}, valuation.Verdict{}, err
	}
	if text != baseline {
		log.Printf("auto-copy: clipboard nova")
	} else {
		log.Printf("auto-copy: clipboard inalterada")
	}

	s.qaMu.Lock()
	unchanged := text == s.lastQuickAdd
	s.qaMu.Unlock()
	if unchanged {
		return parser.Item{}, valuation.Verdict{}, errNoNewCopy
	}

	item, verdict, err := s.evaluateText(text, quickAddMarketTimeout)
	if err == nil {
		s.qaMu.Lock()
		s.lastQuickAdd = text
		s.qaMu.Unlock()
	}
	return item, verdict, err
}

func humanErr(err error) string {
	switch {
	case errors.Is(err, clipboard.ErrEmpty):
		return "Clipboard vazia — copie um item (Ctrl+C) primeiro."
	case errors.Is(err, errNoNewCopy):
		return "Nada novo na clipboard — passe o mouse sobre o item e aperte o atalho."
	case errors.Is(err, clipboard.ErrUnavailable):
		return "Clipboard indisponível."
	case errors.Is(err, parser.ErrUnparsed):
		return "Não consegui reconhecer o item copiado."
	default:
		return "Erro ao avaliar o item."
	}
}

func writeEvalErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, parser.ErrUnparsed):
		writeErr(w, http.StatusBadRequest, "ITEM_UNPARSED")
	case errors.Is(err, errStore):
		writeErr(w, http.StatusInternalServerError, "STORE_ERROR")
	default:
		writeErr(w, http.StatusInternalServerError, "INTERNAL")
	}
}

// handleShortcutGet/Post: estado e troca ao vivo do atalho (FR-14, AC-13).
func (s *Server) handleShortcutGet(w http.ResponseWriter, _ *http.Request) {
	st := hotkey.State{Status: hotkey.StatusUnavailable, Error: "atalho não inicializado"}
	if s.grabber != nil {
		st = s.grabber.State()
	}
	writeJSON(w, http.StatusOK, st)
}

type shortcutRequest struct {
	Combo string `json:"combo"`
}

func (s *Server) handleShortcutPost(w http.ResponseWriter, r *http.Request) {
	var req shortcutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON")
		return
	}
	_, _, canonical, err := hotkey.ParseCombo(req.Combo)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "INVALID_COMBO", "detail": err.Error()})
		return
	}
	if s.grabber == nil {
		writeErr(w, http.StatusServiceUnavailable, "GRABBER_UNAVAILABLE")
		return
	}
	if err := s.grabber.Set(canonical); err != nil {
		// tecla em uso / sem X: o estado detalhado vem no GET
		status := http.StatusConflict
		writeJSON(w, status, map[string]any{"error": "SHORTCUT_REJECTED", "detail": err.Error(), "state": s.grabber.State()})
		return
	}
	if err := s.st.SetSetting("shortcut", canonical); err != nil {
		log.Printf("persistir atalho: %v", err)
	}
	writeJSON(w, http.StatusOK, s.grabber.State())
}

// handleWeightsGet/Post: perfil de pesos ativo (FR-5) — a UI de edição vem
// do clique num item da sessão (T-4.3).
func (s *Server) handleWeightsGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.getProfile())
}

func (s *Server) handleWeightsPost(w http.ResponseWriter, r *http.Request) {
	var p valuation.Profile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON")
		return
	}
	if p.ModWeights == nil {
		p.ModWeights = map[string]float64{}
	}
	if p.ComboWeights == nil {
		p.ComboWeights = map[string]float64{}
	}
	if p.Name == "" {
		p.Name = "default"
	}
	if p.PegarMin <= 0 || p.VerificarMin < 0 {
		writeErr(w, http.StatusBadRequest, "INVALID_PROFILE")
		return
	}
	s.setProfile(p) // efeito imediato nos próximos itens (FR-5, AC-5)
	mw, _ := json.Marshal(p.ModWeights)
	cw, _ := json.Marshal(p.ComboWeights)
	if err := s.st.SaveProfile(store.ProfileRow{
		Name: p.Name, ModWeightsJSON: string(mw), ComboWeightsJSON: string(cw),
		PegarMin: p.PegarMin, VerificarMin: p.VerificarMin, Active: true,
	}); err != nil {
		log.Printf("persistir pesos: %v", err) // memória vale; disco avisa
	}
	writeJSON(w, http.StatusOK, p)
}

// handleSession, sessionView: pilha de itens com total (FR-11, AC-11).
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

// applyMarket: quote cache → trade estimate → calibração → divergência
// (FR-3b, FR-10, ADR-5). Tudo em best-effort: falha ⇒ veredito só pelos pesos.
func (s *Server) applyMarket(item parser.Item, verdict valuation.Verdict, mktTimeout time.Duration) valuation.Verdict {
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

	ctx, cancel := context.WithTimeout(context.Background(), mktTimeout)
	defer cancel()
	low, high, _, err := s.cfg.Trade.Estimate(ctx, spec)
	if err != nil {
		log.Printf("market (%s %s/%s): %v — weights-only", spec.League, spec.Name, spec.Base, err)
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
	case parser.RarityMagic:
		// magic real tem base embutida no nome (linha única) — sem base, a
		// busca manda TODOS os mods (o cliente só usa os que viram stat id);
		// "cold damage to attacks" já restringe o resultado a joias
		if len(item.Mods) == 0 {
			return trade.Spec{}, false
		}
		return trade.Spec{League: s.cfg.League, Base: item.Base, ModLines: item.Mods}, true
	case parser.RarityRare:
		if item.Base == "" {
			return trade.Spec{}, false
		}
		mods := s.engine.RelevantMods(item, s.getProfile(), 4)
		if len(mods) == 0 {
			return trade.Spec{}, false // nenhum mod com peso ⇒ sem comparable útil
		}
		return trade.Spec{League: s.cfg.League, Base: item.Base, ModLines: mods}, true
	}
	return trade.Spec{}, false // Normal: sem mods, sem unique
}

func itemLabel(it parser.Item) string {
	if it.Name != "" {
		return it.Name + " — " + it.Base
	}
	return it.Base
}

// notify: feedback do quick-add em desktop (ADR-7) — best-effort.
func notify(item parser.Item, v valuation.Verdict) {
	body := itemLabel(item) + " → " + v.Decision
	if v.Estimate != nil {
		body += " (" + itoa(v.Estimate.Low) + "–" + itoa(v.Estimate.High) + " " + v.Estimate.Currency + ")"
	}
	notifyMsg("Loot Check: "+v.Decision, body)
}

func notifyMsg(title, body string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "notify-send", "-a", "Loot Check", title, body).Run()
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
