// Package clipboard lê a área de transferência do sistema para o quick-add
// (FR-13): cadeia wl-paste (Wayland) → xclip/xsel (X11) → pbpaste (macOS) →
// powershell (Windows). O primeiro comando existente no PATH que responder
// vence. Falhas viram erros tipados que a API mapeia em códigos.
package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

var (
	// ErrEmpty: clipboard existe mas está vazia (nada copiado).
	ErrEmpty = errors.New("clipboard vazia")
	// ErrUnavailable: nenhum leitor disponível ou todos falharam.
	ErrUnavailable = errors.New("clipboard indisponível")
)

// probes em ordem de preferência; PATH shimável nos testes.
var probes = [][]string{
	{"wl-paste", "--no-newline"},
	{"xclip", "-selection", "clipboard", "-o"},
	{"xsel", "--clipboard", "--output"},
	{"pbpaste"},
	{"powershell", "-NoProfile", "-Command", "Get-Clipboard"},
}

func Read() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tried := false
	var lastErr error
	for _, cmd := range probes {
		path, err := exec.LookPath(cmd[0])
		if err != nil {
			continue
		}
		tried = true
		out, err := exec.CommandContext(ctx, path, cmd[1:]...).Output()
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", cmd[0], err)
			continue
		}
		text := strings.TrimRight(string(out), "\r\n")
		if strings.TrimSpace(text) == "" {
			return "", ErrEmpty
		}
		return text, nil
	}
	if !tried {
		return "", fmt.Errorf("%w: nenhum leitor no PATH", ErrUnavailable)
	}
	return "", fmt.Errorf("%w: %v", ErrUnavailable, lastErr)
}

// WaitForChange espera a clipboard divergir de baseline — o auto-copy do
// quick-add enviou Ctrl+C e o jogo leva alguns ms para preencher (o ponte
// do Hyprland também). No timeout devolve o que havia (re-check do mesmo
// item continua funcionando).
func WaitForChange(baseline string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		text, err := Read()
		if err == nil && text != baseline {
			return text, nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return "", err // segue vazio/indisponível
			}
			return baseline, nil // inalterada
		}
		time.Sleep(50 * time.Millisecond)
	}
}
