package parser

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "items", name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return string(b)
}

func TestParseRare(t *testing.T) {
	item, err := Parse(fixture(t, "rare.txt"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Rarity != RarityRare {
		t.Errorf("Rarity = %q, want Rare", item.Rarity)
	}
	if item.Name != "Bramble Veil" {
		t.Errorf("Name = %q", item.Name)
	}
	if item.Base != "Astral Plate" {
		t.Errorf("Base = %q", item.Base)
	}
	if item.ILvl != 86 {
		t.Errorf("ILvl = %d, want 86", item.ILvl)
	}
	if len(item.Mods) != 5 { // 4 explícitos + 1 crafted
		t.Errorf("Mods = %d (%v), want 5", len(item.Mods), item.Mods)
	}
	if !slices.Contains(item.Mods, "+58 to maximum Life") {
		t.Errorf("mods missing +58 to maximum Life: %v", item.Mods)
	}
	if !slices.Contains(item.Mods, "+14 to Strength") {
		t.Errorf("crafted mod missing: %v", item.Mods)
	}
}

func TestParseUnique(t *testing.T) {
	item, err := Parse(fixture(t, "unique.txt"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Rarity != RarityUnique || item.Name != "Headhunter" || item.Base != "Leather Belt" {
		t.Errorf("got %+v", item)
	}
	if item.ILvl != 84 {
		t.Errorf("ILvl = %d", item.ILvl)
	}
	// "Allocates Fervour" é metadata, não mod
	if len(item.Mods) != 3 {
		t.Errorf("Mods = %v, want 3 (sem 'Allocates')", item.Mods)
	}
	if !slices.Contains(item.Mods, "+40 to maximum Life") {
		t.Errorf("implicit missing: %v", item.Mods)
	}
}

func TestParseMagic(t *testing.T) {
	item, err := Parse(fixture(t, "magic.txt"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Name != "Gale Wand of Excavation" || item.Base != "Imbued Wand" {
		t.Errorf("Name/Base = %q/%q", item.Name, item.Base)
	}
	if len(item.Mods) != 2 {
		t.Errorf("Mods = %v, want 2", item.Mods)
	}
}

// Formato avançado real (2026-11-28): magic com UMA linha de cabeçalho e
// anotações "{ Prefix Modifier ... }" que não são mods.
func TestParseMagicAnnotated(t *testing.T) {
	item, err := Parse(fixture(t, "magic-annotated.txt"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Name != "Entombing Coral Amulet of the Gods" {
		t.Errorf("Name = %q", item.Name)
	}
	if item.Base != "" {
		t.Errorf("Base = %q, queria vazia (magic de linha única)", item.Base)
	}
	if item.ILvl != 86 {
		t.Errorf("ILvl = %d", item.ILvl)
	}
	if len(item.Mods) != 3 {
		t.Fatalf("Mods = %v, queria 3 (sem anotações)", item.Mods)
	}
	for _, m := range item.Mods {
		if strings.HasPrefix(strings.TrimSpace(m), "{") {
			t.Errorf("anotação vazou como mod: %q", m)
		}
	}
	if !slices.Contains(item.Mods, "+54 to Strength") {
		t.Errorf("mod de suffix faltando (ranges devem ser removidos): %v", item.Mods)
	}
	for _, m := range item.Mods {
		if strings.Contains(m, "(") {
			t.Errorf("range do tier vazou no mod: %q", m)
		}
	}
}

func TestParseNormal(t *testing.T) {
	item, err := Parse(fixture(t, "normal.txt"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Rarity != RarityNormal || item.Base != "Astral Plate" || item.Name != "" {
		t.Errorf("got %+v", item)
	}
	if item.ILvl != 86 {
		t.Errorf("ILvl = %d", item.ILvl)
	}
	if len(item.Mods) != 0 {
		t.Errorf("Mods = %v, want none (Sockets é metadata)", item.Mods)
	}
}

func TestParseGarbage(t *testing.T) {
	if _, err := Parse(fixture(t, "garbage.txt")); err == nil {
		t.Fatal("garbage sem erro")
	}
}

func TestParseEmptyAndMissingRarity(t *testing.T) {
	for _, in := range []string{"", "   \n\n", "some random text\nother line"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("input %q sem erro", in)
		}
	}
}

func TestParseCRLF(t *testing.T) {
	text := strings.ReplaceAll(fixture(t, "rare.txt"), "\n", "\r\n")
	item, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse CRLF: %v", err)
	}
	if item.Base != "Astral Plate" || item.ILvl != 86 {
		t.Errorf("CRLF parse wrong: %+v", item)
	}
}
