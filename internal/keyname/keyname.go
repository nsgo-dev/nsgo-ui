// Package keyname matches the letter keys a focused part handles itself.
package keyname

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

// Is reports whether ev is the key of letter, a lowercase Latin one, as
// cx.OnKey matches it: by the letter the layout types, or by the US position
// where the layout types a letter of another script there, such as Cyrillic.
func Is(ev core.KeyEvent, letter string) bool {
	if ev.Key == letter {
		return true
	}
	r, _ := utf8.DecodeRuneInString(ev.Key)
	return r >= utf8.RuneSelf && r != utf8.RuneError && !unicode.In(r, unicode.Latin, unicode.Common, unicode.Inherited) &&
		ev.Code == "Key"+strings.ToUpper(letter)
}
