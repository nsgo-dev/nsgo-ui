// Package text holds the pure text matching of filtering and highlighting
// controls such as a combobox or a command palette: case- and
// diacritic-insensitive folding (Fold), word and fuzzy matching (Match,
// MatchRanges, FuzzyScore) and the segments a highlighted label renders
// (MatchSegments).
//
// Every function is a plain function of its inputs. Ranges are byte offsets
// into the original, unfolded text, so a match found in "creme" highlights
// "Crème" whole.
package text
