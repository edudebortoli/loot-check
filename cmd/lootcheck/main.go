package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/edudebortoli/loot-check/internal/hotkey"
	"github.com/edudebortoli/loot-check/internal/server"
	"github.com/edudebortoli/loot-check/internal/store"
	"github.com/edudebortoli/loot-check/internal/trade"
	"github.com/edudebortoli/loot-check/internal/valuation"
)

// lootcheck — Path of Exile loot checker (MVP: cópia/colagem + quick-add).
// Docs: docs/specs/0001-discovery-loot-check.md · docs/tasks/0001-loot-check-base.md
func main() {
	addr := flag.String("addr", "127.0.0.1:7391", "endereço do servidor local (porta = redirect OAuth, ADR-4)")
	dbPath := flag.String("db", defaultDB(), "caminho do banco SQLite")
	league := flag.String("league", "Covens", "league da trade API (default: liga atual PoE1)")
	flag.Parse()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	profile := valuation.DefaultProfile()
	if row, err := st.ActiveProfile(); err == nil && row != nil {
		if p, err := profileFromRow(row); err == nil {
			profile = p
		} else {
			log.Printf("perfil ativo inválido (%v), usando default", err)
		}
	}

	srv := server.New(st, profile, server.Config{
		League: *league,
		Trade:  trade.New("edudebortoli@users.noreply.github.com"),
	})

	// atalho global do próprio app (FR-13/FR-14, ADR-7)
	combo := "CTRL+F"
	if v, ok, err := st.GetSetting("shortcut"); err == nil && ok && v != "" {
		combo = v
	}
	grabber := hotkey.NewGrabber()
	grabber.SetHandler(srv.HandleHotkey)
	srv.SetGrabber(grabber)
	grabber.Start(combo)
	stGrab := grabber.State()
	log.Printf("atalho global: %s (%s)%s", stGrab.Combo, stGrab.Status, suffix(stGrab.Error))

	fmt.Printf("lootcheck MVP em http://%s  (league: %s, db: %s)\n", *addr, *league, *dbPath)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}

func suffix(e string) string {
	if e != "" {
		return " — " + e
	}
	return ""
}

func defaultDB() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "lootcheck", "lootcheck.db")
}

func profileFromRow(row *store.ProfileRow) (valuation.Profile, error) {
	p := valuation.Profile{
		Name:         row.Name,
		PegarMin:     row.PegarMin,
		VerificarMin: row.VerificarMin,
		ModWeights:   map[string]float64{},
		ComboWeights: map[string]float64{},
	}
	if err := json.Unmarshal([]byte(row.ModWeightsJSON), &p.ModWeights); err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(row.ComboWeightsJSON), &p.ComboWeights); err != nil {
		return p, err
	}
	return p, nil
}
