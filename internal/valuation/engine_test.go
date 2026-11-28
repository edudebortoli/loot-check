package valuation

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/edudebortoli/loot-check/internal/parser"
)

func fixtureItem(t *testing.T, name string) parser.Item {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "items", name))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	item, err := parser.Parse(string(b))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return item
}

func TestEvaluateRareIsPegar(t *testing.T) {
	// life30 + fire10 + cold10 + light10 + str8 = 68 >= 60 (PEGAR),
	// combo life+fire (+6) e life+str (+5) também casam → 79
	item := fixtureItem(t, "rare.txt")
	v := New().Evaluate(item, DefaultProfile())
	if v.Decision != DecisionPegar {
		t.Errorf("Decision = %q (score %.0f), want PEGAR", v.Decision, v.Score)
	}
	if v.Estimate != nil {
		t.Errorf("estimate deve ser null sem mercado (Q-13): %+v", v.Estimate)
	}
	if v.Source != SourceWeightsOnly {
		t.Errorf("Source = %q", v.Source)
	}
	if v.Confidence > 0.7 {
		t.Errorf("confidence %.2f > cap 0.7 (weights-only)", v.Confidence)
	}
	if len(v.Reasons) == 0 || len(v.Reasons) > 3 {
		t.Errorf("Reasons = %v", v.Reasons)
	}
}

func TestEvaluateManaIsIgnorar(t *testing.T) {
	item := parser.Item{
		Rarity: parser.RarityRare,
		Name:   "Mana Bloom",
		Base:   "Sapphire Ring",
		Mods:   []string{"+90 to maximum Mana", "+75 to maximum Mana"},
	}
	v := New().Evaluate(item, DefaultProfile()) // 2×5 = 10 < 25
	if v.Decision != DecisionIgnorar {
		t.Errorf("Decision = %q (score %.0f), want IGNORAR", v.Decision, v.Score)
	}
}

func TestComboBonusApplied(t *testing.T) {
	p := DefaultProfile()
	item := parser.Item{
		Rarity: parser.RarityRare,
		Name:   "Test",
		Base:   "Cobalt Jewel",
		Mods:   []string{"+50 to maximum Life", "+40% to Fire Resistance"},
	}
	v := New().Evaluate(item, p)
	// 30 + 10 = 40 base; combos life+fire (+6) = 46
	if v.Score != 46 {
		t.Errorf("Score = %.0f, want 46 (base 40 + combo 6)", v.Score)
	}
}

func TestNoDoubleCountSameMod(t *testing.T) {
	// "+40 to maximum Life" casa com "# to maximum Life" e — se existisse —
	// com um pattern mais fraco; só o maior vale.
	p := Profile{
		Name: "t", PegarMin: 100, VerificarMin: 50,
		ModWeights:   map[string]float64{"# to maximum Life": 30, "# to maximum": 10},
		ComboWeights: map[string]float64{},
	}
	v := New().Evaluate(parser.Item{Rarity: parser.RarityRare, Mods: []string{"+40 to maximum Life"}}, p)
	if v.Score != 30 {
		t.Errorf("Score = %.0f, want 30 (best pattern only)", v.Score)
	}
}
