package valuation

import (
	"math"
	"sort"

	"github.com/edudebortoli/loot-check/internal/parser"
)

// SourceTrade: veredito com dados de mercado (FR-3b).
const SourceTrade = "trade"

// ApplyMarket merges market data into a weights verdict (ADR-5 camada 3):
// fills the estimate and raises confidence — market-backed but never certain.
func ApplyMarket(v Verdict, est Estimate) Verdict {
	v.Estimate = &est
	v.Source = SourceTrade
	if v.Confidence < 0.9 {
		v.Confidence = math.Round(math.Min(0.9, v.Confidence+0.2)*100) / 100
	}
	return v
}

// RelevantMods returns up to max mod lines with a matching weight > 0, best
// first — these become the comparable query (FR-3a decides relevance, the
// query uses the same patterns).
func (e *Engine) RelevantMods(item parser.Item, p Profile, max int) []string {
	type scored struct {
		mod string
		w   float64
	}
	var out []scored
	for _, mod := range item.Mods {
		best := 0.0
		for pat, w := range p.ModWeights {
			if w > best && e.regex(pat).MatchString(mod) {
				best = w
			}
		}
		if best > 0 {
			out = append(out, scored{mod, best})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].w > out[j].w })
	if len(out) > max {
		out = out[:max]
	}
	mods := make([]string, 0, len(out))
	for _, s := range out {
		mods = append(mods, s.mod)
	}
	return mods
}

// Sample is one (weights score → market mid) observation feeding the
// calibration layer (ADR-5 camada 2).
type Sample struct {
	Score float64
	Mid   float64
}

// Predict fits score → market mid by least squares and returns a ±20% band.
// Needs ≥ 3 samples and a positive slope; otherwise ok=false (FR-10 stays
// silent rather than guessing).
func Predict(samples []Sample, score float64) (low, high int, ok bool) {
	if len(samples) < 3 {
		return 0, 0, false
	}
	var sumX, sumY, sumXY, sumXX float64
	for _, s := range samples {
		sumX += s.Score
		sumY += s.Mid
		sumXY += s.Score * s.Mid
		sumXX += s.Score * s.Score
	}
	n := float64(len(samples))
	den := n*sumXX - sumX*sumX
	if den == 0 {
		return 0, 0, false
	}
	a := (n*sumXY - sumX*sumY) / den
	b := (sumY - a*sumX) / n
	if a <= 0 {
		return 0, 0, false
	}
	pred := a*score + b
	if pred < 1 {
		return 0, 0, false
	}
	return int(math.Round(pred * 0.8)), int(math.Round(pred * 1.2)), true
}

// ApplyDivergence implements FR-10: compare the market estimate against the
// weights-predicted band. Market far below → weights overestimate (PEGAR is
// downgraded to VERIFICAR); far above → flag "barato demais" (weights
// underestimate). No band or no market → verdict unchanged.
func ApplyDivergence(v Verdict, predLow, predHigh int) Verdict {
	if v.Estimate == nil || predLow <= 0 {
		return v
	}
	mid := float64(v.Estimate.Low+v.Estimate.High) / 2
	pMid := float64(predLow+predHigh) / 2
	switch {
	case mid < pMid*0.6:
		if v.Decision == DecisionPegar {
			v.Decision = DecisionVerificar
		}
		v.Reasons = append(v.Reasons, "mercado abaixo do previsto — pesos superestimam")
	case mid > pMid*1.6:
		v.Flag = "barato_demais"
		v.Reasons = append(v.Reasons, "mercado acima do previsto — pesos subestimam")
	}
	return v
}
