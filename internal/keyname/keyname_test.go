package keyname

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestIs(t *testing.T) {
	for _, tt := range []struct {
		name, key, code string
		want            bool
	}{
		{"US", "c", "KeyC", true},
		{"no position", "c", "", true},
		{"Dvorak's C", "c", "KeyI", true},
		{"Dvorak's J at C", "j", "KeyC", false},
		{"Russian at C", "с", "KeyC", true},
		{"Russian elsewhere", "в", "KeyD", false},
		{"Hebrew at C", "ב", "KeyC", true},
		{"accented Latin at C", "ç", "KeyC", false},
		{"named key", "enter", "Enter", false},
		{"empty", "", "KeyC", false},
	} {
		if got := Is(core.KeyEvent{Key: tt.key, Code: tt.code}, "c"); got != tt.want {
			t.Errorf("%s: Is(%q at %s) = %v", tt.name, tt.key, tt.code, got)
		}
	}
}
