// Package store persists the MVP state in SQLite (pure Go — ADR-1):
// session list (FR-11), verdict history (FR-7), weights profiles (FR-5),
// quote cache (Q-12) and calibration (ADR-5, used from fase 2).
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/edudebortoli/loot-check/internal/valuation"

	_ "modernc.org/sqlite"
)

type SessionItem struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Base         string   `json:"base"`
	Rarity       string   `json:"rarity"`
	ILvl         int      `json:"ilvl"`
	Mods         []string `json:"mods"`
	Decision     string   `json:"decision"`
	Confidence   float64  `json:"confidence"`
	Reasons      []string `json:"reasons"`
	EstimateLow  *int     `json:"estimate_low"`
	EstimateHigh *int     `json:"estimate_high"`
	Source       string   `json:"source"`
	CreatedAt    string   `json:"created_at"`
}

type ProfileRow struct {
	Name             string
	ModWeightsJSON   string
	ComboWeightsJSON string
	PegarMin         float64
	VerificarMin     float64
	Active           bool
}

type QuoteRow struct {
	QueryHash string
	Source    string
	PriceLow  int
	PriceHigh int
	Currency  string
	FetchedAt string
}

const schema = `
CREATE TABLE IF NOT EXISTS session_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL DEFAULT '',
  base TEXT NOT NULL,
  rarity TEXT NOT NULL,
  ilvl INTEGER NOT NULL DEFAULT 0,
  mods_json TEXT NOT NULL DEFAULT '[]',
  decision TEXT NOT NULL DEFAULT '',
  confidence REAL NOT NULL DEFAULT 0,
  reasons_json TEXT NOT NULL DEFAULT '[]',
  estimate_low INTEGER,
  estimate_high INTEGER,
  source TEXT NOT NULL DEFAULT 'weights',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS verdict (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_item_id INTEGER REFERENCES session_item(id),
  decision TEXT NOT NULL,
  confidence REAL NOT NULL,
  reasons_json TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS weights_profile (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  mod_weights_json TEXT NOT NULL DEFAULT '{}',
  combo_weights_json TEXT NOT NULL DEFAULT '{}',
  pegar_min REAL NOT NULL DEFAULT 60,
  verificar_min REAL NOT NULL DEFAULT 25,
  active INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS calibration (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  archetype TEXT NOT NULL,
  score REAL NOT NULL,
  price_low INTEGER NOT NULL,
  price_high INTEGER NOT NULL,
  samples INTEGER NOT NULL DEFAULT 1,
  fitted_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS quote (
  query_hash TEXT PRIMARY KEY,
  source TEXT NOT NULL,
  price_low INTEGER NOT NULL,
  price_high INTEGER NOT NULL,
  currency TEXT NOT NULL DEFAULT 'chaos',
  fetched_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS setting (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);`

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir db: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// single local writer: WAL keeps reads cheap while the app writes
	for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON"} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s: %w", pragma, err)
		}
	}
	for _, stmt := range strings.Split(schema, ";") {
		if s := strings.TrimSpace(stmt); s != "" {
			if _, err := db.Exec(s); err != nil {
				db.Close()
				return nil, fmt.Errorf("migrate: %w", err)
			}
		}
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) AppendSessionItem(it SessionItem) (SessionItem, error) {
	mods, err := json.Marshal(orEmpty(it.Mods))
	if err != nil {
		return it, err
	}
	reasons, err := json.Marshal(orEmpty(it.Reasons))
	if err != nil {
		return it, err
	}
	err = s.db.QueryRow(`
		INSERT INTO session_item (name, base, rarity, ilvl, mods_json, decision,
			confidence, reasons_json, estimate_low, estimate_high, source)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)
		RETURNING id, created_at`,
		it.Name, it.Base, it.Rarity, it.ILvl, string(mods), it.Decision,
		it.Confidence, string(reasons), it.EstimateLow, it.EstimateHigh, it.Source,
	).Scan(&it.ID, &it.CreatedAt)
	if err != nil {
		return it, fmt.Errorf("append session item: %w", err)
	}
	return it, nil
}

// ListSession returns the session newest-first (FR-11).
func (s *Store) ListSession() ([]SessionItem, error) {
	rows, err := s.db.Query(`
		SELECT id, name, base, rarity, ilvl, mods_json, decision, confidence,
		       reasons_json, estimate_low, estimate_high, source, created_at
		FROM session_item ORDER BY id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionItem
	for rows.Next() {
		var it SessionItem
		var modsJSON, reasonsJSON string
		if err := rows.Scan(&it.ID, &it.Name, &it.Base, &it.Rarity, &it.ILvl,
			&modsJSON, &it.Decision, &it.Confidence, &reasonsJSON,
			&it.EstimateLow, &it.EstimateHigh, &it.Source, &it.CreatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(modsJSON), &it.Mods)
		json.Unmarshal([]byte(reasonsJSON), &it.Reasons)
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddVerdict records FR-7 history pointing at the session row.
func (s *Store) AddVerdict(sessionItemID int64, decision string, confidence float64, reasons []string) error {
	b, err := json.Marshal(orEmpty(reasons))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO verdict (session_item_id, decision, confidence, reasons_json)
		VALUES (?,?,?,?)`, sessionItemID, decision, confidence, string(b))
	return err
}

func (s *Store) ActiveProfile() (*ProfileRow, error) {
	var p ProfileRow
	var active int
	err := s.db.QueryRow(`
		SELECT name, mod_weights_json, combo_weights_json, pegar_min, verificar_min, active
		FROM weights_profile WHERE active = 1 LIMIT 1`).
		Scan(&p.Name, &p.ModWeightsJSON, &p.ComboWeightsJSON, &p.PegarMin, &p.VerificarMin, &active)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Active = active == 1
	return &p, nil
}

// SaveProfile upserts by name and makes it the single active profile (R-3:
// weights are stored as given — never rewritten by the system).
func (s *Store) SaveProfile(p ProfileRow) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE weights_profile SET active = 0 WHERE active = 1`); err != nil {
		return err
	}
	_, err = tx.Exec(`
		INSERT INTO weights_profile (name, mod_weights_json, combo_weights_json,
			pegar_min, verificar_min, active, updated_at)
		VALUES (?,?,?,?,?,1, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		ON CONFLICT(name) DO UPDATE SET
			mod_weights_json = excluded.mod_weights_json,
			combo_weights_json = excluded.combo_weights_json,
			pegar_min = excluded.pegar_min,
			verificar_min = excluded.verificar_min,
			active = 1,
			updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')`,
		p.Name, p.ModWeightsJSON, p.ComboWeightsJSON, p.PegarMin, p.VerificarMin)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// SaveQuote caches a market quote by query hash (Q-12 TTLs, fase 3).
func (s *Store) SaveQuote(q QueryQuote) error {
	_, err := s.db.Exec(`
		INSERT INTO quote (query_hash, source, price_low, price_high, currency, fetched_at)
		VALUES (?,?,?,?,?,?)
		ON CONFLICT(query_hash) DO UPDATE SET
			source = excluded.source, price_low = excluded.price_low,
			price_high = excluded.price_high, currency = excluded.currency,
			fetched_at = excluded.fetched_at`,
		q.QueryHash, q.Source, q.PriceLow, q.PriceHigh, q.Currency, q.FetchedAt)
	return err
}

type QueryQuote struct {
	QueryHash string
	Source    string
	PriceLow  int
	PriceHigh int
	Currency  string
	FetchedAt string
}

func (s *Store) GetQuote(queryHash string) (*QuoteRow, error) {
	var q QuoteRow
	err := s.db.QueryRow(`
		SELECT query_hash, source, price_low, price_high, currency, fetched_at
		FROM quote WHERE query_hash = ?`, queryHash).
		Scan(&q.QueryHash, &q.Source, &q.PriceLow, &q.PriceHigh, &q.Currency, &q.FetchedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}

// GetSetting lê uma chave de configuração (ex.: "shortcut" — FR-14).
func (s *Store) GetSetting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetSetting grava/upserta uma configuração.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`
		INSERT INTO setting (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// AddCalibrationSample records one (score → market) observation for the
// calibration layer (ADR-5 camada 2, FR-10).
func (s *Store) AddCalibrationSample(archetype string, score, low, high float64) error {
	_, err := s.db.Exec(`
		INSERT INTO calibration (archetype, score, price_low, price_high)
		VALUES (?,?,?,?)`, archetype, score, int(low), int(high))
	return err
}

// CalibrationSamples returns the newest 100 samples for an archetype.
func (s *Store) CalibrationSamples(archetype string) ([]valuation.Sample, error) {
	rows, err := s.db.Query(`
		SELECT score, price_low, price_high FROM calibration
		WHERE archetype = ? ORDER BY id DESC LIMIT 100`, archetype)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []valuation.Sample
	for rows.Next() {
		var score, low, high float64
		if err := rows.Scan(&score, &low, &high); err != nil {
			return nil, err
		}
		out = append(out, valuation.Sample{Score: score, Mid: (low + high) / 2})
	}
	return out, rows.Err()
}
