// Package parser converts Path of Exile item clipboard text (Ctrl+C no jogo)
// into a structured Item. MVP input adapter — spec FR-1, ADR-6.
package parser

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ErrUnparsed is surfaced by the API as ITEM_UNPARSED (spec E-2) — never a crash.
var ErrUnparsed = errors.New("ITEM_UNPARSED")

// Rarity values as they appear after "Rarity:" in the copied text.
type Rarity string

const (
	RarityNormal Rarity = "Normal"
	RarityMagic  Rarity = "Magic"
	RarityRare   Rarity = "Rare"
	RarityUnique Rarity = "Unique"
)

// Item is the shared internal model between the text parser (MVP) and the
// stash JSON API (post-MVP, FR-12) — see ADR-6.
type Item struct {
	Name   string   `json:"name"` // empty for Normal rarity
	Base   string   `json:"base"`
	Rarity Rarity   `json:"rarity"`
	ILvl   int      `json:"ilvl"` // 0 when unknown
	Mods   []string `json:"mods"`
	Raw    string   `json:"raw"`
}

const (
	rarityPrefix = "rarity:"
	sectionSep   = "--------"
)

var rarityByValue = map[string]Rarity{
	"normal": RarityNormal,
	"magic":  RarityMagic,
	"rare":   RarityRare,
	"unique": RarityUnique,
}

// metadataLabels mark sections that are not mods (checked on the section's
// first line, lowercased).
var metadataLabels = []string{
	"requirements:",
	"sockets:",
	"note:",
	"allocates ",
	"item level:",
	"corrupted",
	"mirrored",
	"split",
	"unidentified",
	"tradeable to other players",
	"fractured:",
}

// labeledModSections: first line is a label to drop, remaining lines are mods.
var labeledModSections = []string{
	"crafted mods:",
}

// Parse parses Ctrl+C item text. It never panics: anything that does not look
// like an item returns ErrUnparsed (spec E-2).
func Parse(text string) (Item, error) {
	lines := splitLines(text)

	// formatação real do Ctrl+C começa com "Item Class: ..." antes de Rarity
	// (formato verificado ao vivo 2026-11-28 — fixtures antigas omitiam)
	i := 0
	for i < len(lines) && (lines[i] == "" || strings.HasPrefix(strings.ToLower(lines[i]), "item class:")) {
		i++
	}
	if i >= len(lines) {
		return Item{}, fmt.Errorf("%w: texto vazio", ErrUnparsed)
	}
	first := strings.ToLower(lines[i])
	if !strings.HasPrefix(first, rarityPrefix) {
		return Item{}, fmt.Errorf("%w: primeira linha não é 'Rarity:'", ErrUnparsed)
	}
	rarity, ok := rarityByValue[strings.ToLower(strings.TrimSpace(lines[i][len(rarityPrefix):]))]
	if !ok {
		return Item{}, fmt.Errorf("%w: raridade desconhecida em %q", ErrUnparsed, lines[i])
	}

	// header block: name/base until the first section separator
	i++
	var header []string
	for i < len(lines) && lines[i] != sectionSep {
		if lines[i] != "" {
			header = append(header, lines[i])
		}
		i++
	}

	item := Item{Rarity: rarity, Raw: text}
	switch rarity {
	case RarityNormal:
		if len(header) == 0 {
			return Item{}, fmt.Errorf("%w: raridade Normal sem base", ErrUnparsed)
		}
		item.Base = header[0]
	default:
		switch {
		case rarity == RarityMagic && len(header) == 1:
			// magic real copia UMA linha só (base embutida no nome) —
			// verificado com o Entombing Coral Amulet (2026-11-28)
			item.Name = header[0]
		case len(header) >= 2:
			item.Name = header[0]
			item.Base = header[len(header)-1]
		default:
			return Item{}, fmt.Errorf("%w: cabeçalho sem nome/base (%q)", ErrUnparsed, header)
		}
	}

	// sections
	for i < len(lines) {
		if lines[i] == sectionSep {
			i++
			continue
		}
		var sec []string
		for i < len(lines) && lines[i] != sectionSep {
			if lines[i] != "" {
				sec = append(sec, lines[i])
			}
			i++
		}
		if len(sec) == 0 {
			continue
		}
		firstLine := strings.ToLower(sec[0])
		switch {
		case strings.HasPrefix(firstLine, "item level:"):
			if n, err := strconv.Atoi(strings.TrimSpace(sec[0][len("item level:"):])); err == nil {
				item.ILvl = n
			}
		case hasAnyPrefix(firstLine, labeledModSections):
			for _, m := range sec[1:] {
				item.Mods = append(item.Mods, stripRanges(m))
			}
		case hasAnyPrefix(firstLine, metadataLabels):
			// skip (requirements, sockets, note, allocates, ...)
		default:
			for _, m := range sec {
				item.Mods = append(item.Mods, stripRanges(m))
			}
		}
	}
	return item, nil
}

// rangeRe: o formato avançado de cópia embute a faixa do tier no mod —
// "+54(51-55) to Strength" — e ela quebra os patterns "#" (2026-11-28).
// Os números FORA do parêntese são o valor rolado: remover "(51-55)" devolve
// "+54 to Strength", que casa com os pesos e com o value:{min} do trade.
var rangeRe = regexp.MustCompile(`\([^()]*\)`)

func stripRanges(s string) string {
	return strings.TrimSpace(rangeRe.ReplaceAllString(s, ""))
}

func hasAnyPrefix(lower string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	raw := strings.Split(s, "\n")
	out := make([]string, 0, len(raw))
	for _, l := range raw {
		t := strings.TrimRight(l, " 	")
		// formato avançado de cópia (Alt): "{ Prefix Modifier ... (Tier: 1) }"
		// é anotação, não mod — removida na raiz para as seções não virarem
		// "mods" (ex.: Entombing Coral Amulet, 2026-11-28)
		trimmed := strings.TrimSpace(t)
		if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
			continue
		}
		out = append(out, t)
	}
	return out
}
