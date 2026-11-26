package behavior

// PageItem is one entry of a pagination control: a page, or an ellipsis
// standing for the pages hidden between its neighbours.
type PageItem struct {
	// Page is the 1-based page number, or 0 for an ellipsis.
	Page int
	// Ellipsis marks a gap; Start tells the gap before the current page
	// from the one after it, which keeps the two apart as list keys.
	Ellipsis bool
	Start    bool
}

// PageRange returns the entries a pagination control shows for page of count
// pages: boundaries pages at each end, siblings pages on each side of page,
// and an ellipsis for each gap between them. page is clamped to 1..count and
// negative siblings or boundaries count as 0.
//
// Every page is listed when they fit in the 2*boundaries+2*siblings+3 entries
// a long range shows; otherwise the list keeps that length as page moves, so
// the controls do not shift, and a gap of a single page shows that page
// rather than an ellipsis. No pages give nil.
func PageRange(page, count, siblings, boundaries int) []PageItem {
	if count <= 0 {
		return nil
	}
	page = min(max(page, 1), count)
	siblings, boundaries = max(siblings, 0), max(boundaries, 0)

	// count <= 2*boundaries+2*siblings+3, compared without overflowing.
	half := (count - 2) / 2
	if count <= 3 || boundaries >= half || siblings >= half || boundaries+siblings >= half {
		out := make([]PageItem, count)
		for i := range out {
			out[i].Page = i + 1
		}
		return out
	}

	// The window of siblings around page slides so it neither touches nor
	// overlaps the boundary pages, keeping the entry count constant.
	lo := max(min(page-siblings, count-boundaries-2*siblings-1), boundaries+2)
	hi := min(max(min(page, count-siblings)+siblings, boundaries+2*siblings+2), count-boundaries-1)

	out := make([]PageItem, 0, 2*boundaries+2*siblings+3)
	for p := 1; p <= boundaries; p++ {
		out = append(out, PageItem{Page: p})
	}
	if lo > boundaries+2 {
		out = append(out, PageItem{Ellipsis: true, Start: true})
	} else {
		out = append(out, PageItem{Page: boundaries + 1})
	}
	for p := range hi - lo + 1 {
		out = append(out, PageItem{Page: lo + p})
	}
	if hi < count-boundaries-1 {
		out = append(out, PageItem{Ellipsis: true})
	} else {
		out = append(out, PageItem{Page: count - boundaries})
	}
	for p := range boundaries {
		out = append(out, PageItem{Page: count - boundaries + 1 + p})
	}
	return out
}

// PageCount returns the pages total items fill at size per page, at least 1.
func PageCount(total, size int) int {
	if total <= 0 || size <= 0 {
		return 1
	}
	return (total-1)/size + 1
}
