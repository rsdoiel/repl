package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestKeyLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.log")
	l := &keyLog{path: path}
	r := demo(l)
	defer r.Close()
	m := logged{r, l}
	send := func(msg tea.Msg) { m.Update(msg) }
	read := func() string {
		b, _ := os.ReadFile(path)
		return string(b)
	}

	send(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	if _, err := os.Stat(path); err == nil {
		t.Fatal("logged before being turned on")
	}
	if on, err := l.toggle(); !on || err != nil {
		t.Fatal(on, err)
	}
	send(tea.WindowSizeMsg{Width: 40, Height: 10})
	send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	send(tea.MouseClickMsg{X: 3, Y: 2, Button: tea.MouseLeft})
	send(tea.PasteMsg{Content: "secret"})
	send(tea.EnvMsg{"TOKEN=secret"})
	got := read()
	for _, want := range []string{"size 40x10", "key ctrl+c", "key shift+tab", "mouse click left at 3,2", "paste 6 bytes"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "secret") {
		t.Errorf("pasted text or environment was logged:\n%s", got)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Errorf("log is readable by others: %v %v", info.Mode(), err)
	}
	if on, err := l.toggle(); on || err != nil {
		t.Fatal(on, err)
	}
	send(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	if strings.Contains(read(), "ctrl+z") {
		t.Error("logged after being turned off")
	}
}
