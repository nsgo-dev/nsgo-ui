package text

import (
	"strings"
	"unicode/utf8"
)

// FuzzyScore returns how well query matches text, from 0 for no match to 1,
// to rank the items a fuzzy filter keeps: keep those above 0 and sort them
// by score, highest first. Case and diacritics are ignored. A blank query
// and an equal text score 1; then come a text starting with the query, one
// with a word starting with it and one containing it; last, one with the
// query's letters in order ("gp" in "Git push"), ranked by how many start
// words and run together. Within each tier a shorter text ranks higher.
func FuzzyScore(query, text string) float64 {
	q := strings.Join(strings.Fields(Fold(query)), " ")
	if q == "" {
		return 1
	}
	t := fold(text)
	ft := strings.TrimSpace(t.text)
	if ft == q {
		return 1
	}
	// share grows toward 1 as the query covers more of the text.
	share := float64(utf8.RuneCountInString(q)) / float64(max(utf8.RuneCountInString(ft), 1))
	switch k := t.find(q, false); {
	case strings.HasPrefix(ft, q):
		return 0.8 + 0.19*share
	case t.find(q, true) >= 0:
		return 0.6 + 0.19*share
	case k >= 0:
		return 0.4 + 0.19*share
	}
	quality, picks := subsequence(fold(strings.ReplaceAll(q, " ", "")), t)
	if picks == nil {
		return 0
	}
	return 0.01 + 0.38*quality
}

// fuzzyRanges returns MatchRanges' ranges of Fuzzy mode.
func fuzzyRanges(query, text string) []Range {
	q := strings.Join(strings.Fields(Fold(query)), " ")
	if q == "" {
		return nil
	}
	t := fold(text)
	if k := t.find(q, true); k >= 0 {
		return []Range{t.span(k, q)}
	}
	if k := t.find(q, false); k >= 0 {
		return []Range{t.span(k, q)}
	}
	_, picks := subsequence(fold(strings.ReplaceAll(q, " ", "")), t)
	return runs(t, picks)
}

// subsequence finds the best placement of q's runes in t in order, scoring
// each rune 1, 1 more at a word start and 1 more right after the one before.
// It returns the placement's quality from 0 to 1, and the placed runes of t,
// nil when q's runes are not all in t in order.
func subsequence(q, t folded) (float64, []int) {
	n, m := len(q.runes), len(t.runes)
	if n == 0 || n > m {
		return 0, nil
	}
	const none = -1 << 30
	// score[i][j] is the best score of q[:i+1] with q[i] placed at t[j];
	// from[i][j] the place of q[i-1] in it.
	score := make([][]int, n)
	from := make([][]int, n)
	for i := range n {
		score[i] = make([]int, m)
		from[i] = make([]int, m)
		bestPrev, bestAt := none, -1 // best score[i-1][k] for k < j-1
		for j := range m {
			score[i][j] = none
			if i > 0 && j >= 2 && score[i-1][j-2] > bestPrev {
				bestPrev, bestAt = score[i-1][j-2], j-2
			}
			if q.runes[i].r != t.runes[j].r {
				continue
			}
			s := 1
			if t.wordStart(j) {
				s++
			}
			switch {
			case i == 0:
				score[i][j], from[i][j] = s, -1
			default:
				if j >= 1 && score[i-1][j-1] != none && score[i-1][j-1]+1 >= bestPrev {
					score[i][j], from[i][j] = score[i-1][j-1]+s+1, j-1
				} else if bestPrev != none {
					score[i][j], from[i][j] = bestPrev+s, bestAt
				}
			}
		}
	}
	end, best := -1, none
	for j := range m {
		if score[n-1][j] > best {
			best, end = score[n-1][j], j
		}
	}
	if end < 0 {
		return 0, nil
	}
	picks := make([]int, n)
	for i, j := n-1, end; i >= 0; i-- {
		picks[i] = j
		j = from[i][j]
	}
	// The ideal places every rune together from a word start.
	ideal := 3*n - 1
	span := picks[n-1] - picks[0] + 1
	quality := 0.7*float64(best)/float64(ideal) + 0.3*float64(n)/float64(span)
	return min(quality, 1), picks
}

// runs turns placed runes of t, ascending, into merged original ranges.
func runs(t folded, picks []int) []Range {
	var out []Range
	for i := 0; i < len(picks); {
		j := i + 1
		for j < len(picks) && picks[j] == picks[j-1]+1 {
			j++
		}
		out = append(out, t.original(picks[i], picks[j-1]+1))
		i = j
	}
	return merge(out)
}
