package hotkey

import (
	"testing"
)

func TestParseCombo(t *testing.T) {
	cases := []struct {
		in        string
		wantMods  uint16
		wantKey   string
		wantCanon string
		wantErr   bool
	}{
		{"ctrl+f", maskCtrl, "f", "CTRL+F", false},
		{"CTRL F", maskCtrl, "f", "CTRL+F", false},
		{"Ctrl+Shift+1", maskCtrl | maskShift, "1", "CTRL+SHIFT+1", false},
		{"super+f12", maskMod4, "F12", "SUPER+F12", false},
		{"alt+space", maskMod1, "SPACE", "ALT+SPACE", false},
		{"f", 0, "", "", true},           // sem modificador
		{"ctrl+banana", 0, "", "", true}, // tecla desconhecida
	}
	for _, c := range cases {
		mods, key, canon, err := ParseCombo(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("%q: esperava erro", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if mods != c.wantMods || key != c.wantKey || canon != c.wantCanon {
			t.Errorf("%q → mods=%v key=%q canon=%q, queria %v %q %q",
				c.in, mods, key, canon, c.wantMods, c.wantKey, c.wantCanon)
		}
	}
}

func TestKeysymFor(t *testing.T) {
	if ks, err := keysymFor("f"); err != nil || ks != 0x66 {
		t.Errorf("f → %x, %v", ks, err)
	}
	if ks, err := keysymFor("F1"); err != nil || ks != 0xffc1 {
		t.Errorf("F1 → %x, %v", ks, err)
	}
	if ks, err := keysymFor("F12"); err != nil || ks != 0xffcc {
		t.Errorf("F12 → %x, %v", ks, err)
	}
	if _, err := keysymFor("F13"); err == nil {
		t.Error("F13 deveria falhar")
	}
}
