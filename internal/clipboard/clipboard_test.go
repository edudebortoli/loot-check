package clipboard

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func shim(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestReadContent(t *testing.T) {
	dir := t.TempDir()
	item := "Rarity: Rare\nTest\nBase\n"
	if err := os.WriteFile(filepath.Join(dir, "item.txt"), []byte(item), 0o644); err != nil {
		t.Fatal(err)
	}
	shim(t, "wl-paste", `cat "`+filepath.Join(dir, `item.txt`)+`"`)
	got, err := Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got != "Rarity: Rare\nTest\nBase" {
		t.Errorf("got %q", got)
	}
}

func TestReadEmpty(t *testing.T) {
	shim(t, "wl-paste", "exit 0")
	if _, err := Read(); !errors.Is(err, ErrEmpty) {
		t.Errorf("err = %v, queria ErrEmpty", err)
	}
}

func TestReadProbeFails(t *testing.T) {
	shim(t, "wl-paste", "exit 1")
	if _, err := Read(); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, queria ErrUnavailable", err)
	}
}

func TestReadNoProbes(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // diretório vazio: nenhum leitor
	if _, err := Read(); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, queria ErrUnavailable", err)
	}
}

// Auto-copy: o Ctrl+C do jogo muda a clipboard depois do baseline.
func TestWaitForChangeNewContent(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "n")
	script := `n=$(cat "` + counter + `" 2>/dev/null || echo 0); echo $((n+1)) > "` + counter + `"
if [ "$n" -eq 0 ]; then printf old; else printf "Rarity: Rare"; fi`
	shim(t, "wl-paste", script)
	got, err := WaitForChange("old", 2*time.Second)
	if err != nil {
		t.Fatalf("WaitForChange: %v", err)
	}
	if got != "Rarity: Rare" {
		t.Errorf("got %q, queria o conteúdo novo", got)
	}
}

// Timeout: clipboard não muda → devolve o baseline (re-check continua).
func TestWaitForChangeTimeout(t *testing.T) {
	shim(t, "wl-paste", "printf 'Rarity: Rare'")
	got, err := WaitForChange("Rarity: Rare", 150*time.Millisecond)
	if err != nil {
		t.Fatalf("WaitForChange: %v", err)
	}
	if got != "Rarity: Rare" {
		t.Errorf("got %q, queria o baseline", got)
	}
}
