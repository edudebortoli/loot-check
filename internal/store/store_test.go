package store

import (
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSessionRoundtrip(t *testing.T) {
	s := openTemp(t)
	life := 58
	_ = life
	it, err := s.AppendSessionItem(SessionItem{
		Name: "Bramble Veil", Base: "Astral Plate", Rarity: "Rare", ILvl: 86,
		Mods: []string{"+58 to maximum Life"}, Decision: "PEGAR",
		Confidence: 0.7, Reasons: []string{"+58 to maximum Life (+30)"}, Source: "weights",
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if it.ID == 0 || it.CreatedAt == "" {
		t.Errorf("id/created_at vazios: %+v", it)
	}
	if _, err := s.AppendSessionItem(SessionItem{Base: "Leather Belt", Rarity: "Unique"}); err != nil {
		t.Fatalf("append 2: %v", err)
	}

	list, err := s.ListSession()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	if list[0].Base != "Leather Belt" { // newest first
		t.Errorf("ordem errada: primeiro = %s", list[0].Base)
	}
	if len(list[1].Mods) != 1 || list[1].Mods[0] != "+58 to maximum Life" {
		t.Errorf("mods_json roundtrip: %v", list[1].Mods)
	}

	if err := s.AddVerdict(it.ID, "PEGAR", 0.7, []string{"x"}); err != nil {
		t.Fatalf("add verdict: %v", err)
	}
}

func TestProfileActiveRoundtrip(t *testing.T) {
	s := openTemp(t)
	if row, err := s.ActiveProfile(); err != nil || row != nil {
		t.Fatalf("esperava nil no início: row=%v err=%v", row, err)
	}
	p := ProfileRow{Name: "meu-build", ModWeightsJSON: `{"# to maximum Life":40}`,
		ComboWeightsJSON: `{}`, PegarMin: 70, VerificarMin: 30, Active: true}
	if err := s.SaveProfile(p); err != nil {
		t.Fatalf("save: %v", err)
	}
	// segundo perfil assuma o ativo; o primeiro perde
	p2 := ProfileRow{Name: "outro", ModWeightsJSON: `{}`, ComboWeightsJSON: `{}`,
		PegarMin: 60, VerificarMin: 25, Active: true}
	if err := s.SaveProfile(p2); err != nil {
		t.Fatalf("save 2: %v", err)
	}
	row, err := s.ActiveProfile()
	if err != nil || row == nil {
		t.Fatalf("active: row=%v err=%v", row, err)
	}
	if row.Name != "outro" {
		t.Errorf("active = %q, want outro", row.Name)
	}
}

func TestQuoteRoundtrip(t *testing.T) {
	s := openTemp(t)
	q := QueryQuote{QueryHash: "abc123", Source: "trade", PriceLow: 10,
		PriceHigh: 20, Currency: "chaos", FetchedAt: "2026-11-27T12:00:00Z"}
	if err := s.SaveQuote(q); err != nil {
		t.Fatalf("save quote: %v", err)
	}
	got, err := s.GetQuote("abc123")
	if err != nil || got == nil {
		t.Fatalf("get quote: got=%v err=%v", got, err)
	}
	if got.PriceLow != 10 || got.Source != "trade" {
		t.Errorf("quote roundtrip: %+v", got)
	}
	if none, err := s.GetQuote("nope"); err != nil || none != nil {
		t.Errorf("hash inexistente: %v %v", none, err)
	}
}
