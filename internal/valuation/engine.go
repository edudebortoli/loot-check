// Package valuation implements the weights engine (spec FR-4/FR-5, ADR-5
// layer 1): user-tunable mod/combo weights → PEGAR|VERIFICAR|IGNORAR.
// Estimates come from the market (layers 2-3, fase 2) — until then the
// verdict is weights-only with capped confidence (Q-13).
package valuation

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/edudebortoli/loot-check/internal/parser"
)

const (
	DecisionPegar     = "PEGAR"
	DecisionVerificar = "VERIFICAR"
	DecisionIgnorar   = "IGNORAR"

	// SourceWeightsOnly: sem mercado ainda — confiança limitada (Q-13).
	SourceWeightsOnly = "weights"
)

// Profile holds the user-owned weights (R-3: the system never rewrites them).
type Profile struct {
	Name         string             `json:"name"`
	ModWeights   map[string]float64 `json:"mod_weights"`
	ComboWeights map[string]float64 `json:"combo_weights"`
	PegarMin     float64            `json:"pegar_min"`
	VerificarMin float64            `json:"verificar_min"`
}

// Estimate is null while there is no market data (Q-12/Q-13).
type Estimate struct {
	Low      int    `json:"low"`
	High     int    `json:"high"`
	Currency string `json:"currency"`
}

type Verdict struct {
	Decision   string    `json:"decision"`
	Confidence float64   `json:"confidence"`
	Reasons    []string  `json:"reasons"`
	Score      float64   `json:"score"`
	Estimate   *Estimate `json:"estimate"`
	Source     string    `json:"source"`
	Flag       string    `json:"flag,omitempty"` // FR-10: barato_demais / caro_demais
}

// DefaultProfile is the curated seed (T-2.2): patterns use "#" as number
// wildcard, matched case-insensitively against each mod line.
func DefaultProfile() Profile {
	return Profile{
		Name:         "default",
		PegarMin:     60,
		VerificarMin: 25,
		ModWeights: map[string]float64{
			"# to maximum Life":              30,
			"# to maximum Mana":              5, // exemplo do autor: mana = lixo
			"#% to Fire Resistance":          10,
			"#% to Cold Resistance":          10,
			"#% to Lightning Resistance":     10,
			"#% to Chaos Resistance":         14,
			"# to Strength":                  8,
			"# to Intelligence":              8,
			"# to Dexterity":                 8,
			"#% increased Cast Speed":        18,
			"#% increased Attack Speed":      20,
			"#% increased Spell Damage":      16,
			"#% increased Projectile Damage": 14,
			"# to maximum Energy Shield":     22,
		},
		ComboWeights: map[string]float64{
			"# to maximum Life||#% to Fire Resistance": 6,
			"# to maximum Life||# to Strength":         5,
		},
	}
}

// Engine compiles "#" patterns to regexes with a cache. Safe for concurrent
// use; user-supplied patterns can't produce invalid regexes (QuoteMeta).
type Engine struct {
	mu       sync.RWMutex
	compiled map[string]*regexp.Regexp
}

func New() *Engine {
	return &Engine{compiled: map[string]*regexp.Regexp{}}
}

func (e *Engine) regex(pattern string) *regexp.Regexp {
	e.mu.RLock()
	re, ok := e.compiled[pattern]
	e.mu.RUnlock()
	if ok {
		return re
	}
	re = regexp.MustCompile("(?i)" + strings.ReplaceAll(regexp.QuoteMeta(pattern), "#", `\d+`))
	e.mu.Lock()
	e.compiled[pattern] = re
	e.mu.Unlock()
	return re
}

type reason struct {
	text   string
	weight float64
}

// Evaluate scores the item: per mod, the best-matching pattern wins (no
// double counting); combos add a bonus when both patterns matched somewhere.
func (e *Engine) Evaluate(item parser.Item, p Profile) Verdict {
	var score float64
	var reasons []reason
	matchedPattern := map[string]bool{}

	for _, mod := range item.Mods {
		bestPat := ""
		bestW := 0.0
		for pat, w := range p.ModWeights {
			if w > bestW && e.regex(pat).MatchString(mod) {
				bestPat, bestW = pat, w
			}
		}
		if bestPat == "" {
			continue
		}
		score += bestW
		matchedPattern[bestPat] = true
		reasons = append(reasons, reason{text: fmt.Sprintf("%s (%+.0f)", mod, bestW), weight: bestW})
	}

	for key, bonus := range p.ComboWeights {
		parts := strings.Split(key, "||")
		if len(parts) == 2 && matchedPattern[parts[0]] && matchedPattern[parts[1]] {
			score += bonus
			reasons = append(reasons, reason{text: fmt.Sprintf("combo: %s (%+.0f)", key, bonus), weight: bonus})
		}
	}

	sort.Slice(reasons, func(i, j int) bool { return reasons[i].weight > reasons[j].weight })
	out := make([]string, 0, 3)
	for i, r := range reasons {
		if i == 3 {
			break
		}
		out = append(out, r.text)
	}
	if out == nil {
		out = []string{}
	}

	var decision string
	switch {
	case score >= p.PegarMin:
		decision = DecisionPegar
	case score >= p.VerificarMin:
		decision = DecisionVerificar
	default:
		decision = DecisionIgnorar
	}

	// weights-only confidence: grows with score, hard-capped — without the
	// market we never claim more than "moderada" (Q-13).
	conf := 0.5
	if p.PegarMin > 0 {
		conf = 0.5 + 0.5*math.Min(1, score/p.PegarMin)
	}
	if conf > 0.7 {
		conf = 0.7
	}

	return Verdict{
		Decision:   decision,
		Confidence: math.Round(conf*100) / 100,
		Reasons:    out,
		Score:      score,
		Estimate:   nil,
		Source:     SourceWeightsOnly,
	}
}
