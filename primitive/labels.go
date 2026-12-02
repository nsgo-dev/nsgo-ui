package primitive

import (
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// labels are the names visible labels give the controls they label
// (core.View.LabelFor), by the control's Ref.
var labels = struct {
	sync.Mutex
	by map[*core.Ref][]*labelEntry
}{by: map[*core.Ref][]*labelEntry{}}

type labelEntry struct {
	text func() string
}

// ProvideLabel records text as the name the visible label rendered by cx
// gives the control ref refers to, until cx is cleaned up: a Component
// with that Ref and no name of its own or of its field is named by it for
// agents.
func ProvideLabel(cx *core.Scope, ref *core.Ref, text func() string) {
	if ref == nil || text == nil {
		return
	}
	e := &labelEntry{text: text}
	labels.Lock()
	labels.by[ref] = append(labels.by[ref], e)
	labels.Unlock()
	cx.Cleanup(func() {
		labels.Lock()
		defer labels.Unlock()
		list := labels.by[ref]
		for i, x := range list {
			if x == e {
				list = append(list[:i:i], list[i+1:]...)
				break
			}
		}
		if len(list) == 0 {
			delete(labels.by, ref)
		} else {
			labels.by[ref] = list
		}
	})
}

// LabelOfRef returns the name the first visible label recorded with
// ProvideLabel gives the control ref refers to, or "".
func LabelOfRef(cx *core.Scope, ref *core.Ref) string {
	if ref == nil {
		return ""
	}
	labels.Lock()
	list := labels.by[ref]
	labels.Unlock()
	for _, e := range list {
		if s := core.Untracked(cx, e.text); s != "" {
			return s
		}
	}
	return ""
}
