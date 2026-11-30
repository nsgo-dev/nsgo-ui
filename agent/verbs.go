package agent

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// defaultVerbs are the method names, besides Set plus a capital letter, an
// Entry.API offers agents when the entry declares no actions.
var defaultVerbs = []string{
	"open", "close", "toggle", "select", "clear", "next", "previous", "first", "last",
	"play", "pause", "show", "hide", "expand", "collapse", "increment", "decrement",
	"reset", "submit", "add", "remove", "insert",
}

// actionsOf returns e's declared actions, or else those its API offers.
func actionsOf(e Entry) map[string]ActionFunc {
	if len(e.Actions) > 0 || e.API == nil {
		return e.Actions
	}
	return apiActions(e.API)
}

// apiActions picks api's methods named Set plus a capital letter or a
// default verb.
func apiActions(api any) map[string]ActionFunc {
	v := reflect.ValueOf(api)
	if !v.IsValid() {
		return nil
	}
	out := map[string]ActionFunc{}
	t := v.Type()
	for i := range t.NumMethod() {
		name := t.Method(i).Name
		verb := ""
		switch {
		case len(name) > 3 && strings.HasPrefix(name, "Set") && unicode.IsUpper(rune(name[3])):
			verb = "set" + name[3:]
		case slices.Contains(defaultVerbs, lowerFirst(name)):
			verb = lowerFirst(name)
		default:
			continue
		}
		out[verb] = methodAction(verb, v.Method(i))
	}
	return out
}

var errorType = reflect.TypeFor[error]()

// methodAction calls fn with args converted to its parameter types.
func methodAction(verb string, fn reflect.Value) ActionFunc {
	ft := fn.Type()
	return func(args []any) (any, error) {
		n := ft.NumIn()
		fixed := n
		if ft.IsVariadic() {
			fixed = n - 1
		}
		if len(args) < fixed {
			return nil, fmt.Errorf("%s takes %d arguments, not %d", verb, fixed, len(args))
		}
		if !ft.IsVariadic() && len(args) > n {
			return nil, fmt.Errorf("%s takes %d arguments, not %d", verb, n, len(args))
		}
		in := make([]reflect.Value, 0, len(args))
		for j, arg := range args {
			pt := ft.In(min(j, n-1))
			if ft.IsVariadic() && j >= fixed {
				pt = pt.Elem()
			}
			av, err := convertArg(arg, pt)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", verb, err)
			}
			in = append(in, av)
		}
		outs := fn.Call(in)
		var result any
		for _, out := range outs {
			if out.Type() == errorType {
				if !out.IsNil() {
					return nil, out.Interface().(error)
				}
				continue
			}
			if result == nil {
				result = out.Interface()
			}
		}
		return result, nil
	}
}

// convertArg converts a JSON-shaped argument to t.
func convertArg(arg any, t reflect.Type) (reflect.Value, error) {
	if arg == nil {
		switch t.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map:
			return reflect.Zero(t), nil
		}
		return reflect.Value{}, fmt.Errorf("takes a %s, not null", t)
	}
	av := reflect.ValueOf(arg)
	if av.Type().AssignableTo(t) {
		return av, nil
	}
	switch {
	case t.Kind() == reflect.Bool:
		return reflect.Value{}, fmt.Errorf("takes true or false, not %s", show(arg))
	case isNumberKind(t.Kind()):
		f, ok := number(arg)
		if !ok {
			return reflect.Value{}, fmt.Errorf("takes a number, not %s", show(arg))
		}
		if isIntKind(t.Kind()) && (f != math.Trunc(f) || math.IsInf(f, 0)) {
			return reflect.Value{}, fmt.Errorf("takes a whole number, not %s", show(arg))
		}
		return reflect.ValueOf(f).Convert(t), nil
	case t.Kind() == reflect.String:
		if _, ok := number(arg); ok && av.Kind() != reflect.String {
			return reflect.ValueOf(fmt.Sprint(arg)).Convert(t), nil
		}
	case t.Kind() == reflect.Slice:
		var items []any
		if av.Kind() == reflect.Slice {
			for k := range av.Len() {
				items = append(items, av.Index(k).Interface())
			}
		} else {
			items = []any{arg}
		}
		out := reflect.MakeSlice(t, 0, len(items))
		for _, item := range items {
			iv, err := convertArg(item, t.Elem())
			if err != nil {
				return reflect.Value{}, err
			}
			out = reflect.Append(out, iv)
		}
		return out, nil
	case av.Type().ConvertibleTo(t) && av.Kind() == t.Kind():
		return av.Convert(t), nil
	}
	return reflect.Value{}, fmt.Errorf("takes a %s, not %s", t, show(arg))
}

func isIntKind(k reflect.Kind) bool {
	return k >= reflect.Int && k <= reflect.Uintptr
}

func isNumberKind(k reflect.Kind) bool {
	return isIntKind(k) || k == reflect.Float32 || k == reflect.Float64
}

// number reads v as a number: a Go number, or text starting with one.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case string:
		field := strings.Fields(n)
		if len(field) == 0 {
			return 0, false
		}
		f, err := strconv.ParseFloat(field[0], 64)
		return f, err == nil
	case bool, nil:
		return 0, false
	}
	rv := reflect.ValueOf(v)
	switch {
	case isIntKind(rv.Kind()) && rv.Kind() >= reflect.Uint:
		return float64(rv.Uint()), true
	case isIntKind(rv.Kind()):
		return float64(rv.Int()), true
	case rv.Kind() == reflect.Float32 || rv.Kind() == reflect.Float64:
		return rv.Float(), true
	}
	return 0, false
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// setterOf returns rec's set<Key> action and its name.
func setterOf(rec *record, key string) (ActionFunc, string) {
	name := "set" + upperFirst(key)
	return actionsOf(rec.entry)[name], name
}

// lookupAction returns the action named name on rec, or the one a verb
// stands for: open and show set "open" (or "visible", "expanded") to true,
// close and hide to false; toggle flips a boolean key; expand, collapse,
// play and pause set "expanded" and "playing"; select sets the value;
// clear empties it; next, previous, first and last move through the items
// or pages; increment and decrement step a number; reset restores the
// values held before the first change; click and submit press. Verbs are
// callable without being listed in the component's actions.
func lookupAction(rec *record, name string) (ActionFunc, string) {
	actions := actionsOf(rec.entry)
	if fn, ok := actions[name]; ok {
		return fn, name
	}
	state := func() map[string]any { return rawState(rec) }
	setBool := func(keys []string, want func(cur bool) bool) (ActionFunc, string) {
		st := state()
		for _, key := range keys {
			fn, setName := setterOf(rec, key)
			if fn == nil {
				continue
			}
			if _, isBool := st[key].(bool); !isBool && st[key] != nil {
				continue
			}
			return func(_ []any) (any, error) {
				cur, _ := state()[key].(bool)
				return fn([]any{want(cur)})
			}, setName
		}
		return nil, ""
	}
	on := func(bool) bool { return true }
	off := func(bool) bool { return false }
	switch name {
	case "click", "submit":
		if fn := actions["press"]; fn != nil {
			return fn, "press"
		}
	case "open", "show":
		return setBool([]string{"open", "visible", "expanded"}, on)
	case "close", "hide":
		return setBool([]string{"open", "visible", "expanded"}, off)
	case "expand":
		return setBool([]string{"expanded", "open"}, on)
	case "collapse":
		return setBool([]string{"expanded", "open"}, off)
	case "play":
		return setBool([]string{"playing"}, on)
	case "pause":
		return setBool([]string{"playing"}, off)
	case "toggle":
		if fn, n := setBool([]string{"checked", "pressed", "open", "expanded", "playing", "selected"}, func(cur bool) bool { return !cur }); fn != nil {
			return fn, n
		}
		if fn := actions["press"]; fn != nil {
			return fn, "press"
		}
	case "select":
		if fn := actions["setValue"]; fn != nil {
			return fn, "setValue"
		}
	case "clear":
		if fn := actions["setValue"]; fn != nil {
			return func(_ []any) (any, error) {
				if v := reflect.ValueOf(state()["value"]); v.IsValid() && v.Kind() == reflect.Slice {
					return fn([]any{[]any{}})
				}
				return fn([]any{""})
			}, "setValue"
		}
	case "next", "previous", "first", "last":
		return moveAction(rec, name)
	case "increment", "decrement":
		fn := actions["setValue"]
		if fn == nil {
			break
		}
		return func(_ []any) (any, error) {
			st := state()
			cur, ok := number(st["value"])
			if !ok {
				return nil, fmt.Errorf("%s has no number to %s", nameOf(rec), name)
			}
			step, ok := number(st["step"])
			if !ok || step <= 0 {
				step = 1
			}
			if name == "decrement" {
				step = -step
			}
			next := cur + step
			if lo, ok := number(st["min"]); ok {
				next = max(next, lo)
			}
			if hi, ok := number(st["max"]); ok {
				next = min(next, hi)
			}
			return fn([]any{next})
		}, "setValue"
	case "reset":
		if len(rec.initial) == 0 {
			return func(_ []any) (any, error) { return nil, nil }, "reset"
		}
		return func(_ []any) (any, error) {
			for _, key := range sortedKeys(rec.initial) {
				if fn, _ := setterOf(rec, key); fn != nil {
					if _, err := fn([]any{rec.initial[key]}); err != nil {
						return nil, err
					}
				}
			}
			return nil, nil
		}, "reset"
	}
	return nil, ""
}

// moveAction moves rec's page or value to the next, previous, first or
// last page or enabled item.
func moveAction(rec *record, verb string) (ActionFunc, string) {
	actions := actionsOf(rec.entry)
	if fn := actions["setPage"]; fn != nil {
		return func(_ []any) (any, error) {
			st := rawState(rec)
			page, _ := number(st["page"])
			last, ok := number(st["pageCount"])
			if !ok {
				last, ok = number(st["pages"])
			}
			switch verb {
			case "next":
				page++
			case "previous":
				page--
			case "first":
				page = 1
			case "last":
				if !ok {
					return nil, fmt.Errorf("%s does not tell its last page", nameOf(rec))
				}
				page = last
			}
			if page < 1 || ok && page > last {
				return nil, fmt.Errorf("%s has no %s page", nameOf(rec), verb)
			}
			return fn([]any{page})
		}, "setPage"
	}
	fn := actions["setValue"]
	if fn == nil || rec.entry.Items == nil {
		return nil, ""
	}
	return func(_ []any) (any, error) {
		var items []Item
		for _, it := range rec.entry.Items() {
			if !it.Disabled {
				items = append(items, it)
			}
		}
		if len(items) == 0 {
			return nil, fmt.Errorf("%s has no items", nameOf(rec))
		}
		cur := fmt.Sprint(rawState(rec)["value"])
		at := slices.IndexFunc(items, func(it Item) bool { return it.Value == cur })
		switch verb {
		case "first":
			at = 0
		case "last":
			at = len(items) - 1
		case "next":
			at = min(at+1, len(items)-1)
		case "previous":
			if at < 0 {
				at = 0
			}
			at = max(at-1, 0)
		}
		return fn([]any{items[at].Value})
	}, "setValue"
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// rawState returns rec's state, secrets included, for the bridge's own
// checks.
func rawState(rec *record) map[string]any {
	if rec.entry.State == nil {
		return nil
	}
	return rec.entry.State()
}

func isSecret(rec *record) bool { return rec.meta.Secret || rec.entry.Secret }

// nameOf names rec in messages: its label, or kind, and ref.
func nameOf(rec *record) string {
	name := labelOf(rec.entry)
	if name == "" {
		name = rec.entry.Kind
	}
	return fmt.Sprintf("%s (%s)", name, rec.entry.ID)
}

// show writes v for a message: text quoted, the rest as Go prints it.
func show(v any) string {
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	return fmt.Sprint(v)
}

// same reports whether two state values are equal as an agent sees them.
func same(a, b any) bool {
	if fmt.Sprint(a) == fmt.Sprint(b) {
		return true
	}
	fa, okA := number(a)
	fb, okB := number(b)
	_, strA := a.(string)
	_, strB := b.(string)
	return okA && okB && !strA && !strB && fa == fb
}

// checkRange refuses a number outside the component's min and max before
// setValue changes anything.
func checkRange(rec *record, name string, args []any) string {
	if name != "setValue" || len(args) == 0 {
		return ""
	}
	st := rawState(rec)
	lo, okLo := number(st["min"])
	hi, okHi := number(st["max"])
	if !okLo && !okHi {
		return ""
	}
	if _, isNum := number(st["value"]); !isNum && st["value"] != nil {
		return ""
	}
	v, ok := number(args[0])
	if !ok {
		return ""
	}
	if okLo && v < lo || okHi && v > hi {
		switch {
		case okLo && okHi:
			return fmt.Sprintf("setValue on %s takes a number from %v to %v, not %v", nameOf(rec), lo, hi, v)
		case okLo:
			return fmt.Sprintf("setValue on %s takes a number from %v, not %v", nameOf(rec), lo, v)
		default:
			return fmt.Sprintf("setValue on %s takes a number up to %v, not %v", nameOf(rec), hi, v)
		}
	}
	return ""
}

// primaryKey is the state key a step without one is about.
func primaryKey(st map[string]any) string {
	for _, key := range []string{"value", "checked", "pressed", "open", "expanded", "selected", "page"} {
		if _, ok := st[key]; ok {
			return key
		}
	}
	return ""
}

// verify checks that a step's change took: a set holds the value asked
// for, clear empties, open and close leave the popup so, and a step that
// moves (increment, next, toggle, ...) changed something. Secret values are
// not compared.
func verify(rec *record, step Step, name string, before map[string]any, res any) (code, msg string) {
	if _, pending := res.(*Pending); pending || isSecret(rec) || rec.entry.State == nil {
		return "", ""
	}
	after := rawState(rec)
	if after == nil {
		return "", ""
	}
	still := func(key string) string {
		return fmt.Sprintf("%s on %s didn't take: it is still %s", step.Action, nameOf(rec), show(after[key]))
	}
	switch step.Action {
	case "increment", "decrement", "next", "previous", "toggle":
		if fmt.Sprint(before) == fmt.Sprint(after) {
			key := primaryKey(after)
			return "no_change", fmt.Sprintf("%s on %s changed nothing: it is still %s", step.Action, nameOf(rec), show(after[key]))
		}
		return "", ""
	case "clear":
		if v, ok := after["value"]; ok && !isEmpty(v) {
			return "not_applied", still("value")
		}
		return "", ""
	case "open", "close", "show", "hide":
		want := step.Action == "open" || step.Action == "show"
		for _, key := range []string{"open", "visible"} {
			if got, ok := after[key].(bool); ok {
				if got != want {
					return "not_applied", still(key)
				}
				return "", ""
			}
		}
		return "", ""
	}
	if !isSetter(name) || len(step.Args) == 0 || !isSetter(step.Action) && step.Action != "select" {
		return "", ""
	}
	key := lowerFirst(name[3:])
	got, ok := after[key]
	if !ok || same(got, step.Args[0]) || res != nil && same(got, res) {
		return "", ""
	}
	if want, ok := step.Args[0].(string); ok && rec.entry.Items != nil {
		for _, it := range rec.entry.Items() {
			if strings.EqualFold(strings.TrimSpace(it.Label), strings.TrimSpace(want)) && same(got, it.Value) {
				return "", ""
			}
		}
	}
	return "not_applied", fmt.Sprintf("%s on %s didn't take: it is still %s", step.Action, nameOf(rec), show(got))
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String, reflect.Slice, reflect.Map:
		return rv.Len() == 0
	}
	return false
}

// checkExpect compares rec's state with args: [value] checks the main key
// (value, checked, pressed, open, ...), [key, value] a named one. A value
// also matches by its item's label.
func (b *Bridge) checkExpect(rec *record, args []any) error {
	if len(args) == 0 {
		return errors.New("expect requires an expected value")
	}
	if isSecret(rec) {
		return errors.New("cannot inspect secret component value")
	}
	if rec.entry.State == nil {
		return fmt.Errorf("%s exposes no state", nameOf(rec))
	}
	st := rec.entry.State()
	want := args[0]
	key := primaryKey(st)
	if len(args) > 1 {
		if k, ok := args[0].(string); ok {
			if _, has := st[k]; has {
				key, want = k, args[1]
			}
		}
	}
	if key == "" {
		return fmt.Errorf("%s has no value to check in %v", nameOf(rec), st)
	}
	got := st[key]
	if same(got, want) {
		return nil
	}
	if w, ok := want.(string); ok && rec.entry.Items != nil {
		for _, it := range rec.entry.Items() {
			if strings.EqualFold(strings.TrimSpace(it.Label), strings.TrimSpace(w)) && same(got, it.Value) {
				return nil
			}
		}
	}
	return fmt.Errorf("%s of %s is %s, not %s", key, nameOf(rec), show(got), show(want))
}
