package behavior_test

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
)

// pages renders a page list as "1 … 4 [5] 6 … 10".
func pages(items []behavior.PageItem, current int) string {
	parts := make([]string, len(items))
	for i, it := range items {
		switch {
		case it.Ellipsis:
			parts[i] = "…"
		case it.Page == current:
			parts[i] = "[" + strconv.Itoa(it.Page) + "]"
		default:
			parts[i] = strconv.Itoa(it.Page)
		}
	}
	return strings.Join(parts, " ")
}

func TestPageRange(t *testing.T) {
	tests := []struct {
		name                            string
		page, count, siblings, boundary int
		want                            string
	}{
		{"no pages", 1, 0, 1, 1, ""},
		{"negative count", 1, -3, 1, 1, ""},
		{"one page", 1, 1, 1, 1, "[1]"},
		{"page clamped to one page", 9, 1, 1, 1, "[1]"},
		{"fits in slots", 4, 7, 1, 1, "1 2 3 [4] 5 6 7"},
		{"middle", 5, 10, 1, 1, "1 … 4 [5] 6 … 10"},
		{"start", 1, 10, 1, 1, "[1] 2 3 4 5 … 10"},
		{"near start fills single gap", 4, 10, 1, 1, "1 2 3 [4] 5 … 10"},
		{"end", 10, 10, 1, 1, "1 … 6 7 8 9 [10]"},
		{"near end", 7, 10, 1, 1, "1 … 6 [7] 8 9 10"},
		{"page below one", -4, 10, 1, 1, "[1] 2 3 4 5 … 10"},
		{"page above count", 99, 10, 1, 1, "1 … 6 7 8 9 [10]"},
		{"no siblings", 5, 10, 0, 1, "1 … [5] … 10"},
		{"no boundaries", 5, 10, 1, 0, "… 4 [5] 6 …"},
		{"no boundaries at start", 1, 10, 1, 0, "[1] 2 3 4 …"},
		{"two of each", 10, 20, 2, 2, "1 2 … 8 9 [10] 11 12 … 19 20"},
		{"negative options are zero", 5, 10, -1, -1, "… [5] …"},
		{"huge siblings lists all", 2, 5, math.MaxInt, 1, "1 [2] 3 4 5"},
		{"huge boundaries lists all", 2, 5, 1, math.MaxInt, "1 [2] 3 4 5"},
		{"huge count", 500_000_000, 1_000_000_000, 1, 1, "1 … 499999999 [500000000] 500000001 … 1000000000"},
		{"max int count end", math.MaxInt, math.MaxInt, 1, 1,
			"1 … " + strconv.Itoa(math.MaxInt-4) + " " + strconv.Itoa(math.MaxInt-3) + " " +
				strconv.Itoa(math.MaxInt-2) + " " + strconv.Itoa(math.MaxInt-1) + " [" + strconv.Itoa(math.MaxInt) + "]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := behavior.PageRange(tt.page, tt.count, tt.siblings, tt.boundary)
			current := min(max(tt.page, 1), max(tt.count, 1))
			if got := pages(items, current); got != tt.want {
				t.Fatalf("PageRange(%d, %d, %d, %d) = %q, want %q", tt.page, tt.count, tt.siblings, tt.boundary, got, tt.want)
			}
		})
	}
}

func TestPageRangeKeepsLength(t *testing.T) {
	const count, siblings, boundaries = 30, 2, 1
	want := 2*boundaries + 2*siblings + 3
	for page := 1; page <= count; page++ {
		items := behavior.PageRange(page, count, siblings, boundaries)
		if len(items) != want {
			t.Fatalf("page %d: %d entries (%s), want %d", page, len(items), pages(items, page), want)
		}
		seen := false
		for i, it := range items {
			if it.Page == page {
				seen = true
			}
			if it.Ellipsis && it.Start != (i < len(items)/2) {
				t.Fatalf("page %d: ellipsis at %d has Start=%v", page, i, it.Start)
			}
			if i > 0 && !it.Ellipsis && !items[i-1].Ellipsis && it.Page != items[i-1].Page+1 {
				t.Fatalf("page %d: pages not consecutive in %s", page, pages(items, page))
			}
		}
		if !seen {
			t.Fatalf("page %d missing from %s", page, pages(items, page))
		}
	}
}

func TestPageCount(t *testing.T) {
	tests := []struct{ total, size, want int }{
		{0, 10, 1}, {1, 10, 1}, {10, 10, 1}, {11, 10, 2}, {95, 10, 10}, {5, 0, 1}, {-3, 10, 1},
	}
	for _, tt := range tests {
		if got := behavior.PageCount(tt.total, tt.size); got != tt.want {
			t.Fatalf("PageCount(%d, %d) = %d, want %d", tt.total, tt.size, got, tt.want)
		}
	}
}
