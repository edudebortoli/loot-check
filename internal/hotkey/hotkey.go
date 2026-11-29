// Package hotkey registra um atalho global no X11 (grab na root window) —
// ADR-7, estilo Awakened PoE Trade. Vale para clientes XWayland (o jogo);
// com foco em janela Wayland nativa o X server não vê a tecla (limitação
// documentada). Sem DISPLAY → estado `unavailable`, o app segue pela colagem.
package hotkey

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

type Status string

const (
	StatusActive      Status = "active"
	StatusInUse       Status = "in_use"
	StatusUnavailable Status = "unavailable"
)

// masks X (xproto deste fork não gera as constantes de modificador).
const (
	maskShift uint16 = 1
	maskLock  uint16 = 2
	maskCtrl  uint16 = 4
	maskMod1  uint16 = 8
	maskMod2  uint16 = 16
	maskMod4  uint16 = 64
	// buttonMask: Button1..Button8 (bits 8-15) — presentes no State de
	// qualquer tecla enquanto um botão do mouse está pressionado.
	buttonMask uint16 = 0xff00
)

// State é o que a UI mostra (FR-14).
type State struct {
	Status Status `json:"status"`
	Combo  string `json:"combo"`
	Error  string `json:"error,omitempty"`
}

var modNames = map[string]uint16{
	"CTRL":  maskCtrl,
	"ALT":   maskMod1,
	"SHIFT": maskShift,
	"SUPER": maskMod4,
}
var modOrder = []string{"CTRL", "ALT", "SHIFT", "SUPER"}

// ParseCombo aceita "ctrl+f", "CTRL F", "Super+F1" — exige ≥1 modificador
// (atalho sem modificador roubaria teclas do jogo). Retorna o combo canônico
// (modificadores em caixa alta; letras minúsculas, demais caixa alta).
func ParseCombo(s string) (mods uint16, key, canonical string, err error) {
	parts := strings.FieldsFunc(strings.TrimSpace(s), func(r rune) bool {
		return r == '+' || r == ' ' || r == ',' || r == '	'
	})
	if len(parts) < 2 {
		return 0, "", "", fmt.Errorf("atalho precisa de modificador (ex.: CTRL+F)")
	}
	key = normalizeKey(parts[len(parts)-1])
	for _, p := range parts[:len(parts)-1] {
		m, ok := modNames[strings.ToUpper(p)]
		if !ok {
			return 0, "", "", fmt.Errorf("modificador desconhecido: %s", p)
		}
		mods |= m
	}
	if _, err := keysymFor(key); err != nil {
		return 0, "", "", err
	}
	var names []string
	for _, m := range modOrder {
		if mods&modNames[m] != 0 {
			names = append(names, m)
		}
	}
	return mods, key, strings.Join(names, "+") + "+" + strings.ToUpper(key), nil
}

// normalizeKey: letras em minúscula ("F"→"f"), o resto em maiúscula
// ("space"→"SPACE", "f12"→"F12").
func normalizeKey(k string) string {
	if len(k) == 1 {
		return strings.ToLower(k)
	}
	return strings.ToUpper(k)
}

// keysymFor cobre letras, dígitos, F1–F12 e as teclas nomeadas do MVP.
func keysymFor(key string) (xproto.Keysym, error) {
	if len(key) == 1 {
		c := key[0]
		if c >= 'A' && c <= 'Z' {
			c += 32 // keymap: maiúcula → keysym minúscula
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			return xproto.Keysym(c), nil
		}
		return 0, fmt.Errorf("tecla não suportada: %q", key)
	}
	if len(key) == 2 && key[0] == 'F' && key[1] >= '1' && key[1] <= '9' {
		return xproto.Keysym(0xffc0) + xproto.Keysym(key[1]-'0'), nil
	}
	if key == "F10" || key == "F11" || key == "F12" {
		return xproto.Keysym(0xffc0) + xproto.Keysym((key[1]-'0')*10+(key[2]-'0')), nil
	}
	named := map[string]xproto.Keysym{
		"SPACE": 0x20, "TAB": 0xff09, "ENTER": 0xff0d, "ESC": 0xff1b,
		"BACKSPACE": 0xff08, "UP": 0xff52, "DOWN": 0xff54,
		"LEFT": 0xff51, "RIGHT": 0xff53,
		"CONTROL": 0xffe3, "SHIFT": 0xffe1, "ALT": 0xffe9, "SUPER": 0xffeb,
	}
	if ks, ok := named[key]; ok {
		return ks, nil
	}
	return 0, fmt.Errorf("tecla não suportada: %q", key)
}

// ResolveKeycode procura o keycode no keymap do display (usado pelo grab e
// pela ferramenta de teste tools/xtestkey).
func ResolveKeycode(c *xgb.Conn, key string) (xproto.Keycode, error) {
	ks, err := keysymFor(key)
	if err != nil {
		return 0, err
	}
	setup := xproto.Setup(c)
	min, max := setup.MinKeycode, setup.MaxKeycode
	for first := min; first <= max; {
		n := int(max-first) + 1
		if n > 255 {
			n = 255
		}
		reply, err := xproto.GetKeyboardMapping(c, first, byte(n)).Reply()
		if err != nil {
			return 0, fmt.Errorf("keymap: %w", err)
		}
		per := int(reply.KeysymsPerKeycode)
		if per > 0 {
			for i, sym := range reply.Keysyms {
				if sym == ks {
					return first + xproto.Keycode(i/per), nil
				}
			}
		}
		first += xproto.Keycode(n)
	}
	return 0, fmt.Errorf("keycode para %q não encontrado no keymap", key)
}

// Grabber mantém o grab ativo e o estado exposto na UI.
type Grabber struct {
	mu       sync.Mutex
	conn     *xgb.Conn
	root     xproto.Window
	handler  func()
	state    State
	keycode  xproto.Keycode
	mods     uint16
	lastFire time.Time
	stopped  bool
}

func NewGrabber() *Grabber {
	return &Grabber{state: State{Status: StatusUnavailable}}
}

func (g *Grabber) SetHandler(h func()) { g.handler = h }

// Start conecta ao X e registra o combo inicial. Falha de conexão não é
// fatal: o estado fica `unavailable` e a colagem continua funcionando.
func (g *Grabber) Start(combo string) {
	display := os.Getenv("DISPLAY")
	if display == "" {
		g.mu.Lock()
		g.state.Error = "DISPLAY não definido"
		g.mu.Unlock()
		return
	}
	conn, err := xgb.NewConnDisplay(display)
	if err != nil {
		g.mu.Lock()
		g.state.Error = err.Error()
		g.mu.Unlock()
		return
	}
	g.mu.Lock()
	g.conn = conn
	g.root = xproto.Setup(conn).DefaultScreen(conn).Root
	g.mu.Unlock()

	go g.loop()
	if err := g.Set(combo); err != nil {
		logf("atalho %s: %v", combo, err)
	}
}

// Set re-registra o grab ao vivo (AC-13): resolve o keycode, solta o grab
// anterior e pega o novo com as variantes CapsLock/NumLock.
func (g *Grabber) Set(combo string) error {
	mods, key, canonical, err := ParseCombo(combo)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conn == nil {
		g.state = State{Status: StatusUnavailable, Combo: canonical, Error: "sem conexão X"}
		return fmt.Errorf("sem conexão X")
	}
	keycode, err := ResolveKeycode(g.conn, key)
	if err != nil {
		g.state = State{Status: StatusUnavailable, Combo: canonical, Error: err.Error()}
		return err
	}
	// solta o anterior
	if g.keycode != 0 {
		for _, v := range variantes(g.mods) {
			_ = xproto.UngrabKeyChecked(g.conn, g.keycode, g.root, v).Check()
		}
	}
	// pega o novo — BadAccess (tecla em uso) vira status in_use (FR-14)
	for _, v := range variantes(mods) {
		if err := xproto.GrabKeyChecked(g.conn, false, g.root, v, keycode,
			xproto.GrabModeAsync, xproto.GrabModeAsync).Check(); err != nil {
			g.state = State{Status: StatusInUse, Combo: canonical, Error: err.Error()}
			return fmt.Errorf("tecla em uso: %w", err)
		}
	}
	g.keycode, g.mods = keycode, mods
	g.state = State{Status: StatusActive, Combo: canonical}
	return nil
}

func variantes(mods uint16) []uint16 {
	base := []uint16{mods}
	for _, extra := range []uint16{maskLock, maskMod2, maskLock | maskMod2} {
		base = append(base, mods|extra)
	}
	return base
}

func (g *Grabber) State() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.state
}

func (g *Grabber) loop() {
	for {
		g.mu.Lock()
		conn := g.conn
		stopped := g.stopped
		g.mu.Unlock()
		if conn == nil || stopped {
			return
		}
		ev, err := conn.WaitForEvent()
		if err != nil || ev == nil {
			g.mu.Lock()
			if g.state.Status == StatusActive {
				g.state = State{Status: StatusUnavailable, Combo: g.state.Combo, Error: "conexão X encerrada"}
			}
			g.mu.Unlock()
			return
		}
		ke, ok := ev.(xproto.KeyPressEvent)
		if !ok {
			continue
		}
		logf("keypress: detail=%d state=%d (grab: keycode=%d mods=%d)", ke.Detail, ke.State, g.keycode, g.mods)
		g.mu.Lock()
		// ignora botões do mouse (Button1-5 = bits 8-12 — você clica o tempo
		// todo em jogo) e Caps/NumLock; modificadores extras continuam
		// bloqueando (Ctrl+Alt+F não dispara um grab de Ctrl+F)
		clean := uint16(ke.State) &^ buttonMask &^ maskLock &^ maskMod2
		match := g.state.Status == StatusActive &&
			clean == g.mods &&
			ke.Detail == g.keycode &&
			time.Since(g.lastFire) >= 500*time.Millisecond // auto-repeat do X não repete o quick-add
		if match {
			g.lastFire = time.Now()
		}
		h := g.handler
		g.mu.Unlock()
		if match && h != nil {
			h() // fora do lock: o handler faz I/O (clipboard, mercado)
		}
	}
}

// Close solta o grab e fecha a conexão.
func (g *Grabber) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopped = true
	if g.conn != nil {
		if g.keycode != 0 {
			for _, v := range variantes(g.mods) {
				_ = xproto.UngrabKeyChecked(g.conn, g.keycode, g.root, v).Check()
			}
		}
		g.conn.Close()
		g.conn = nil
	}
}

// SendChord pressiona uma combinação via XTEST na janela focada — usado
// pelo quick-add para copiar o item em hover (Ctrl+C) sem o jogador soltar
// o mouse (UX 2026-11-28: só Ctrl+F). Não mexe no foco: o evento vai para a
// janela que já está focada (o jogo). Regras de macro da GGG: invocada
// manualmente pelo usuário, uma função, uma ação — cabe.
func SendChord(combo string) error {
	mods, key, _, err := ParseCombo(combo)
	if err != nil {
		return err
	}
	display := os.Getenv("DISPLAY")
	if display == "" {
		return fmt.Errorf("DISPLAY não definido")
	}
	conn, err := xgb.NewConnDisplay(display)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		return err
	}
	keycode, err := ResolveKeycode(conn, key)
	if err != nil {
		return err
	}
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	var modCodes []xproto.Keycode
	for _, name := range modKeyNames(mods) {
		mc, err := ResolveKeycode(conn, name)
		if err != nil {
			return err
		}
		if err := xtest.FakeInputChecked(conn, xproto.KeyPress, byte(mc), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
			return err
		}
		modCodes = append(modCodes, mc)
	}
	if err := xtest.FakeInputChecked(conn, xproto.KeyPress, byte(keycode), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
		return err
	}
	if err := xtest.FakeInputChecked(conn, xproto.KeyRelease, byte(keycode), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
		return err
	}
	for i := len(modCodes) - 1; i >= 0; i-- {
		if err := xtest.FakeInputChecked(conn, xproto.KeyRelease, byte(modCodes[i]), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
			return err
		}
	}
	return nil
}

// Simulate pressiona e solta o combo via XTEST — usada por tools/xtestkey
// para verificar AC-12 ao vivo sem o jogo aberto.
func Simulate(display, combo string) error {
	mods, key, _, err := ParseCombo(combo)
	if err != nil {
		return err
	}
	_ = mods
	conn, err := xgb.NewConnDisplay(display)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		return err
	}
	keycode, err := ResolveKeycode(conn, key)
	if err != nil {
		return err
	}
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	// com foco em janela Wayland o X não recebe tecla — foca a root, simula,
	// e restaura o foco anterior
	const revertToPointerRoot = byte(0) // RevertToPointerRoot (não gerado no fork)
	prev, _ := xproto.GetInputFocus(conn).Reply()
	if err := xproto.SetInputFocusChecked(conn, revertToPointerRoot, root, xproto.TimeCurrentTime).Check(); err != nil {
		return err
	}
	// o grab exige a máscara de modificadores — é preciso segurar os mods
	// via XTEST antes da tecla (bug encontrado no teste ao vivo 2026-11-28)
	var modCodes []xproto.Keycode
	for _, name := range modKeyNames(mods) {
		mc, err := ResolveKeycode(conn, name)
		if err != nil {
			return err
		}
		if err := xtest.FakeInputChecked(conn, xproto.KeyPress, byte(mc), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
			return err
		}
		modCodes = append(modCodes, mc)
	}
	// botão do mouse pressionado durante a tecla — reproduz o caso real
	// (state=260 derrubou o match; bug ao vivo 2026-11-28) e cobre a régua
	// do buttonMask a cada execução do teste
	if err := xtest.FakeInputChecked(conn, xproto.ButtonPress, 1, xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
		return err
	}
	if err := xtest.FakeInputChecked(conn, xproto.KeyPress, byte(keycode), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
		return err
	}
	if err := xtest.FakeInputChecked(conn, xproto.KeyRelease, byte(keycode), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
		return err
	}
	if err := xtest.FakeInputChecked(conn, xproto.ButtonRelease, 1, xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
		return err
	}
	for i := len(modCodes) - 1; i >= 0; i-- {
		if err := xtest.FakeInputChecked(conn, xproto.KeyRelease, byte(modCodes[i]), xproto.TimeCurrentTime, root, 0, 0, 0).Check(); err != nil {
			return err
		}
	}
	if prev != nil {
		_ = xproto.SetInputFocusChecked(conn, revertToPointerRoot, prev.Focus, xproto.TimeCurrentTime).Check()
	}
	return nil
}

// modKeyNames mapeia a máscara para o keysym nomeado da tecla mod (ordem
// fixa: shift, ctrl, alt, super).
func modKeyNames(mods uint16) []string {
	var out []string
	if mods&maskShift != 0 {
		out = append(out, "SHIFT")
	}
	if mods&maskCtrl != 0 {
		out = append(out, "CONTROL")
	}
	if mods&maskMod1 != 0 {
		out = append(out, "ALT")
	}
	if mods&maskMod4 != 0 {
		out = append(out, "SUPER")
	}
	return out
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "hotkey: "+format+"\n", args...)
}
