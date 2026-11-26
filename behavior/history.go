package behavior

import "slices"

const defaultHistoryMax = 100

// HistoryOptions configures InputHistory.
type HistoryOptions struct {
	// Max caps stored entries; defaults to 100.
	Max int
	// Initial seeds prior entries oldest-first.
	Initial []string
}

// InputHistory navigates previously submitted text entries with Prev/Next while
// preserving the user's unsent draft.
type InputHistory struct {
	max     int
	entries []string
	cursor  int // len(entries) means editing the unsent draft
	draft   string
}

// NewInputHistory creates an InputHistory buffer.
func NewInputHistory(opts HistoryOptions) *InputHistory {
	maxLen := opts.Max
	if maxLen <= 0 {
		maxLen = defaultHistoryMax
	}
	entries := slices.Clone(opts.Initial)
	if len(entries) > maxLen {
		entries = entries[len(entries)-maxLen:]
	}
	return &InputHistory{
		max:     maxLen,
		entries: entries,
		cursor:  len(entries),
	}
}

// Push appends entry to history (ignoring empty strings and consecutive
// duplicates) and resets the cursor to the end.
func (h *InputHistory) Push(entry string) {
	if entry == "" {
		return
	}
	if n := len(h.entries); n == 0 || h.entries[n-1] != entry {
		h.entries = append(h.entries, entry)
		if len(h.entries) > h.max {
			h.entries = h.entries[len(h.entries)-h.max:]
		}
	}
	h.cursor = len(h.entries)
	h.draft = ""
}

// Prev moves one step older, saving currentDraft when stepping out of the live
// draft position.
func (h *InputHistory) Prev(currentDraft string) (string, bool) {
	if len(h.entries) == 0 || h.cursor == 0 {
		return "", false
	}
	if h.cursor == len(h.entries) {
		h.draft = currentDraft
	}
	h.cursor--
	return h.entries[h.cursor], true
}

// Next moves one step newer, restoring the saved draft when returning past the
// newest entry.
func (h *InputHistory) Next() (string, bool) {
	if h.cursor >= len(h.entries) {
		return "", false
	}
	h.cursor++
	if h.cursor == len(h.entries) {
		return h.draft, true
	}
	return h.entries[h.cursor], true
}

// Reset cancels active history browsing and returns the cursor to the draft.
func (h *InputHistory) Reset() {
	h.cursor = len(h.entries)
	h.draft = ""
}

// Entries returns a copy of stored entries oldest-first.
func (h *InputHistory) Entries() []string {
	return slices.Clone(h.entries)
}
