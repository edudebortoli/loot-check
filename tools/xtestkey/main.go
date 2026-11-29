// tools/xtestkey — simula a combinação via XTEST para verificar AC-12 ao
// vivo (atalho do app dispara quick-add) sem precisar do jogo aberto.
//
//	go run ./tools/xtestkey "CTRL+F"
package main

import (
	"fmt"
	"os"

	"github.com/edudebortoli/loot-check/internal/hotkey"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func main() {
	combo := "CTRL+F"
	if len(os.Args) > 1 {
		combo = os.Args[1]
	}
	display := os.Getenv("DISPLAY")
	if display == "" {
		fmt.Fprintln(os.Stderr, "DISPLAY não definido")
		os.Exit(1)
	}
	// diagnóstico: foco atual e mapa de modificadores do display
	if conn, err := xgb.NewConnDisplay(display); err == nil {
		if f, err := xproto.GetInputFocus(conn).Reply(); err == nil {
			fmt.Printf("debug: foco atual = %d\n", f.Focus)
		}
		if setup := xproto.Setup(conn); setup != nil {
			for _, name := range []string{"f", "CONTROL"} {
				if kc, err := hotkey.ResolveKeycode(conn, name); err == nil {
					fmt.Printf("debug: %s → keycode %d\n", name, kc)
				} else {
					fmt.Printf("debug: %s → ERRO %v\n", name, err)
				}
			}
		}
		conn.Close()
	}
	if err := hotkey.Simulate(display, combo); err != nil {
		fmt.Fprintln(os.Stderr, "simular:", err)
		os.Exit(1)
	}
	fmt.Println("simulado:", combo)
}
