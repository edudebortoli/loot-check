package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/edudebortoli/loot-check/internal/server"
	"github.com/edudebortoli/loot-check/internal/store"
	"github.com/edudebortoli/loot-check/internal/valuation"
)

// lootcheck — Path of Exile loot checker (MVP: entrada por cópia/colagem).
// Docs: docs/specs/0001-discovery-loot-check.md · docs/tasks/0001-loot-check-base.md
func main() {
	addr := flag.String("addr", "127.0.0.1:7391", "endereço do servidor local (porta = redirect OAuth, ADR-4)")
	dbPath := flag.String("db", defaultDB(), "caminho do banco SQLite")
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

	srv := server.New(st, profile)
	fmt.Printf("lootcheck MVP em http://%s  (db: %s)\n", *addr, *dbPath)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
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
