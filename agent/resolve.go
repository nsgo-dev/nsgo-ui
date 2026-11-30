package agent

import (
	"fmt"
	"strings"
)

// resolve finds the component ref names: a ref ID; a label, exact before
// partial and shown before not shown; or a kind. "A > B" names B inside
// the place A, where a place is a Section or a container holding B (a tab
// list, a dialog, an accordion, by its label or kind); every word of A must
// appear in B's places, and places can be chained ("Settings > Billing >
// Auto renew").
func (b *Bridge) resolve(ref string, allowHidden bool) (*record, *ActError) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, &ActError{Ref: ref, Code: "invalid_ref", Message: "empty ref"}
	}
	var candidates []*record
	for _, rec := range b.orderedRecords() {
		if rec.meta.Hidden {
			continue
		}
		if !allowHidden && !isVisible(rec) {
			continue
		}
		candidates = append(candidates, rec)
	}

	for _, rec := range candidates {
		if rec.entry.ID == ref {
			return rec, nil
		}
	}
	if l := b.reg.leftByID(ref); l != nil {
		name := l.last.Label
		if name == "" {
			name = l.last.Component
		}
		return nil, &ActError{Ref: ref, Code: "gone", Message: fmt.Sprintf("%s (%s) left the screen; take a snapshot, or query, to find what is there now", name, ref)}
	}

	parts := strings.Split(ref, ">")
	for i := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(parts[i]))
	}
	targetLower := parts[len(parts)-1]
	places := parts[:len(parts)-1]

	inPlaces := func(rec *record) bool {
		if len(places) == 0 {
			return true
		}
		hay := strings.ToLower(strings.Join(b.placeNames(rec), " "))
		for _, place := range places {
			for _, word := range strings.Fields(place) {
				if !strings.Contains(hay, word) {
					return false
				}
			}
		}
		return true
	}

	var exactVis, exactHid, subVis, subHid, kindVis []*record
	for _, rec := range candidates {
		if !inPlaces(rec) {
			continue
		}
		lbl := strings.ToLower(labelOf(rec.entry))
		vis := isVisible(rec)
		switch {
		case lbl != "" && lbl == targetLower:
			if vis {
				exactVis = append(exactVis, rec)
			} else {
				exactHid = append(exactHid, rec)
			}
		case lbl != "" && targetLower != "" && strings.Contains(lbl, targetLower):
			if vis {
				subVis = append(subVis, rec)
			} else {
				subHid = append(subHid, rec)
			}
		case strings.ToLower(rec.entry.Kind) == targetLower && vis:
			kindVis = append(kindVis, rec)
		}
	}

	for _, group := range [][]*record{exactVis, subVis, exactHid, subHid, kindVis} {
		switch {
		case len(group) == 1:
			return group[0], nil
		case len(group) > 1:
			var refs, names []string
			for _, rec := range group {
				refs = append(refs, rec.entry.ID)
				names = append(names, rec.entry.ID+" "+b.pathOf(rec))
			}
			return nil, &ActError{
				Ref:     ref,
				Code:    "ambiguous",
				Message: fmt.Sprintf("%q names %d components: %s. Use a ref, or name a place as in \"Section > Label\".", ref, len(group), strings.Join(names, ", ")),
				Matches: refs,
			}
		}
	}

	var available []string
	for _, rec := range candidates {
		if isVisible(rec) {
			available = append(available, fmt.Sprintf("%s (%s %q)", rec.entry.ID, rec.entry.Kind, labelOf(rec.entry)))
		}
	}
	return nil, &ActError{
		Ref:     ref,
		Code:    "not_found",
		Message: fmt.Sprintf("no component matched %q; visible: [%s]", ref, strings.Join(available, ", ")),
	}
}

// placeNames returns the names of the places holding rec: its sections and
// the label and kind of each container it is registered inside.
func (b *Bridge) placeNames(rec *record) []string {
	names := append([]string(nil), rec.meta.Sections...)
	seen := map[string]bool{}
	for _, token := range rec.meta.Regions {
		id := placeID(token)
		if seen[id] {
			continue
		}
		seen[id] = true
		if place := b.recordByID(id); place != nil && place != rec {
			names = append(names, labelOf(place.entry), place.entry.Kind)
		}
	}
	return names
}

// pathOf writes rec as "Section > Label" for messages.
func (b *Bridge) pathOf(rec *record) string {
	label := labelOf(rec.entry)
	if label == "" {
		label = rec.entry.Kind
	}
	if s := sectionOf(rec.meta); s != "" {
		return s + " > " + label
	}
	return label
}
