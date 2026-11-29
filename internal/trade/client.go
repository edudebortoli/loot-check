// Package trade is the trade API client (spec FR-3, NFR-2/NFR-5, ADR-3):
// stats index (mod text → stat id), comparable search + fetch, and price
// estimation with listing discount (ADR-5 layer 2).
package trade

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL = "https://www.pathofexile.com"
	// listingDiscount: asking prices skew high (ADR-5 camada 2).
	listingDiscount = 0.75
	statsTTL        = 24 * time.Hour
	maxStatFilters  = 4
	fetchBatch      = 10
	maxListings     = 20
)

var ErrNoResults = errors.New("trade: sem resultados")

type Client struct {
	BaseURL string
	HTTP    *http.Client
	UA      string
	limiter *hostLimiter
	now     func() time.Time

	statsMu sync.Mutex
	stats   *statIndex
	statsAt time.Time
}

func New(contact string) *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 10 * time.Second},
		UA:      fmt.Sprintf("loot-check/0.1 (contact: %s)", contact),
		limiter: newHostLimiter(2.5, 3),
		now:     time.Now,
	}
}

// Spec describes what to search for: uniques by name, rares by base + the
// weight-relevant mods (FR-3a decides relevance, FR-3b confirms via market).
type Spec struct {
	League   string
	Name     string // unique name
	Base     string // base type for rares
	ModLines []string
}

// Hash keys the quote cache (Q-12: comparables TTL 30 min).
func (s Spec) Hash() string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s", s.League, s.Name, s.Base)
	for _, m := range s.ModLines {
		fmt.Fprintf(h, "|%s", m)
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// --- stats index -----------------------------------------------------------

type statEntry struct{ ID, Text string }

type statIndex struct {
	byType   map[string][]statEntry
	compiled map[string]*regexp.Regexp
}

var numRe = regexp.MustCompile(`\d+`)

func (idx *statIndex) re(text string) *regexp.Regexp {
	if re, ok := idx.compiled[text]; ok {
		return re
	}
	// "#" é o placeholder numérico do trade — mesma convenção dos pesos;
	// aceita decimal ("3.9 Life per second") porque mods reais têm ponto
	re := regexp.MustCompile("(?i)" + strings.ReplaceAll(regexp.QuoteMeta(text), "#", `\d+(?:\.\d+)?`))
	idx.compiled[text] = re
	return re
}

func hasLetter(s string) bool {
	return strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

// match maps a mod line to a trade stat id. Entradas degeneradas (texto "#")
// casam com qualquer coisa e são puladas; entre os que casam, vence o texto
// MAIS LONGO (mais específico) — o primeiro-da-lista escolhia stat errado
// (bug ao vivo 2026-11-28: regen recebeu id "#"). Devolve o primeiro número
// do mod como valor do filtro.
func (idx *statIndex) match(mod string) (string, float64, bool) {
	bestID := ""
	bestLen := -1
	for _, cat := range []string{"explicit", "crafted", "implicit"} {
		for _, e := range idx.byType[cat] {
			if bestLen >= len(e.Text) || !hasLetter(e.Text) {
				continue
			}
			if idx.re(e.Text).MatchString(mod) {
				bestID, bestLen = e.ID, len(e.Text)
			}
		}
	}
	if bestID == "" {
		return "", 0, false
	}
	num := 0.0
	if m := numRe.FindString(mod); m != "" {
		n, _ := strconv.ParseFloat(m, 64)
		num = n
	}
	return bestID, num, true
}

func (c *Client) ensureStats(ctx context.Context) (*statIndex, error) {
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	if c.stats != nil && c.now().Sub(c.statsAt) < statsTTL {
		return c.stats, nil
	}
	body, err := c.do(ctx, http.MethodGet, "/api/trade/data/stats", nil)
	if err != nil {
		if c.stats != nil { // stale é melhor que nada (Q-12 espírito)
			return c.stats, nil
		}
		return nil, err
	}
	var payload struct {
		Result []struct {
			ID      string `json:"id"`
			Entries []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
				Type string `json:"type"`
			} `json:"entries"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode stats: %w", err)
	}
	idx := &statIndex{byType: map[string][]statEntry{}, compiled: map[string]*regexp.Regexp{}}
	for _, cat := range payload.Result {
		for _, e := range cat.Entries {
			idx.byType[cat.ID] = append(idx.byType[cat.ID], statEntry{ID: e.ID, Text: e.Text})
		}
	}
	c.stats, c.statsAt = idx, c.now()
	return idx, nil
}

// Warmup prefetches the stats index (called at startup so the first paste
// isn't the one paying the 2 MB fetch).
func (c *Client) Warmup(ctx context.Context) {
	_, _ = c.ensureStats(ctx)
}

// --- search/fetch ------------------------------------------------------------

type searchBody struct {
	Query struct {
		Name  string       `json:"name,omitempty"`
		Type  string       `json:"type,omitempty"`
		Stats []statFilter `json:"stats,omitempty"`
	} `json:"query"`
	Sort struct {
		Price string `json:"price"`
	} `json:"sort"`
}

type statFilter struct {
	Type    string `json:"type"`
	Filters []struct {
		ID    string `json:"id"`
		Value *struct {
			Min float64 `json:"min"`
		} `json:"value,omitempty"`
	} `json:"filters"`
}

func (c *Client) Search(ctx context.Context, spec Spec) (string, []string, error) {
	var body searchBody
	// Sem filtro "status": com ele a busca de uniques voltou 1 id em vez de
	// 100 (verificado ao vivo 2026-11-27); fetch já descarta listing morto.
	body.Query.Name = spec.Name
	body.Query.Type = spec.Base
	body.Sort.Price = "asc"

	if len(spec.ModLines) > 0 {
		idx, err := c.ensureStats(ctx)
		if err != nil {
			return "", nil, err
		}
		// Um único grupo "and": o prefixo do id (explicit./crafted./implicit.)
		// já carrega a categoria. Format verified live 2026-11-27 — o campo
		// "type" do grupo é o operador booleano, não a categoria.
		var filters []struct {
			ID    string `json:"id"`
			Value *struct {
				Min float64 `json:"min"`
			} `json:"value,omitempty"`
		}
		for _, mod := range spec.ModLines {
			id, val, ok := idx.match(mod)
			if !ok {
				continue
			}
			f := struct {
				ID    string `json:"id"`
				Value *struct {
					Min float64 `json:"min"`
				} `json:"value,omitempty"`
			}{ID: id}
			// min só no mod de maior peso; os demais são presença — AND de
			// quatro T1s juntos não retornava nenhum item (live 2026-11-27).
			if len(filters) == 0 {
				min := val
				f.Value = &struct {
					Min float64 `json:"min"`
				}{Min: min}
			}
			filters = append(filters, f)
		}
		if len(filters) > 0 {
			body.Query.Stats = []statFilter{{Type: "and", Filters: filters}}
		}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return "", nil, err
	}
	raw, err := c.do(ctx, http.MethodPost, "/api/trade/search/"+url.PathEscape(spec.League), payload)
	if err != nil {
		return "", nil, err
	}
	var resp struct {
		ID     string   `json:"id"`
		Result []string `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", nil, fmt.Errorf("decode search: %w", err)
	}
	return resp.ID, resp.Result, nil
}

type listingPrice struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

func (c *Client) fetchPrices(ctx context.Context, queryID string, ids []string) ([]listingPrice, error) {
	var out []listingPrice
	for start := 0; start < len(ids); start += fetchBatch {
		end := min(start+fetchBatch, len(ids))
		path := "/api/trade/fetch/" + strings.Join(ids[start:end], ",") + "?query=" + url.QueryEscape(queryID)
		raw, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Result []struct {
				Listing struct {
					Price listingPrice `json:"price"`
				} `json:"listing"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return nil, fmt.Errorf("decode fetch: %w", err)
		}
		for _, r := range resp.Result {
			out = append(out, r.Listing.Price)
		}
	}
	return out, nil
}

// spread amostra ids uniformemente (janela dos primeiros `window`) — com
// sort price asc, pegar só os N primeiros enviesa para o piso do mercado.
func spread(ids []string, n, window int) []string {
	if len(ids) <= n {
		return ids
	}
	if len(ids) > window {
		ids = ids[:window]
	}
	if n > len(ids) {
		n = len(ids)
	}
	out := make([]string, 0, n)
	step := float64(len(ids)) / float64(n)
	for i := 0; i < n; i++ {
		out = append(out, ids[int(float64(i)*step)])
	}
	return out
}

// Estimate runs search + fetch and returns the discounted p25–p75 band of
// chaos-priced asking listings (ADR-5 layer 2, v1: flat discount).
func (c *Client) Estimate(ctx context.Context, spec Spec) (low, high, n int, err error) {
	queryID, ids, err := c.Search(ctx, spec)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(ids) == 0 {
		return 0, 0, 0, ErrNoResults
	}
	ids = spread(ids, maxListings, 300)
	prices, err := c.fetchPrices(ctx, queryID, ids)
	if err != nil {
		return 0, 0, 0, err
	}
	var chaos []float64
	for _, p := range prices {
		if p.Currency == "chaos" && p.Amount > 0 {
			chaos = append(chaos, p.Amount*listingDiscount)
		}
	}
	if len(chaos) == 0 {
		log.Printf("trade estimate: ids=%d listings=%d chaos=0", len(ids), len(prices)) // TEMP debug
		return 0, 0, 0, ErrNoResults
	}
	sort.Float64s(chaos)
	lo := chaos[(len(chaos)-1)*1/4]
	hi := chaos[(len(chaos)-1)*3/4]
	low, high = int(lo+0.5), int(hi+0.5)
	if high < low {
		high = low
	}
	return low, high, len(chaos), nil
}

// --- transport ---------------------------------------------------------------

func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	if err := c.limiter.wait(ctx); err != nil {
		return nil, err
	}
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UA)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	c.limiter.observeResponse(resp)
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("trade: rate limited (429)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("trade: HTTP %d em %s", resp.StatusCode, path)
	}
	return io.ReadAll(resp.Body)
}
