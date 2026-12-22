package project

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Match ranks paths by an ordered, case-insensitive subsequence. Bound the
// sorted list so typing a common letter doesn't sort the entire project.
func Match(ctx context.Context, files []Item, query string, limit int) ([]Item, int) {
	type hit struct {
		item  Item
		score int
	}
	compare := func(a, b hit) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.item.Path, b.item.Path))
	}
	needle := []rune(strings.ToLower(query))
	best := make([]hit, 0, limit+1)
	total := 0
	for _, file := range files {
		if ctx.Err() != nil {
			return nil, 0
		}
		score, ok := rank(file.Path, needle, nil)
		if !ok {
			continue
		}
		total++
		h := hit{file, score}
		// Count every hit, but skip the binary search when a full list
		// already ends with a better match.
		if limit == 0 || len(best) == limit && compare(h, best[limit-1]) > 0 {
			continue
		}
		i, _ := slices.BinarySearchFunc(best, h, compare)
		best = slices.Insert(best, i, h)
		best = best[:min(len(best), limit)]
	}
	out := make([]Item, len(best))
	for i, h := range best {
		out[i] = h.item
	}
	return out, total
}

// MatchOffsets returns the matched byte offsets in path, reusing dst.
// Only visible results need positions. Scoring the full scan records none.
func MatchOffsets(path, query string, dst []int) []int {
	needle := []rune(strings.ToLower(query))
	if cap(dst) < len(needle) {
		dst = make([]int, len(needle))
	}
	dst = dst[:len(needle)]
	if _, ok := rank(path, needle, dst); !ok {
		return dst[:0]
	}
	return dst
}

func rank(path string, needle []rune, offsets []int) (int, bool) {
	if len(needle) == 0 {
		return -strings.Count(path, string(filepath.Separator)), true
	}
	// Prefer a filename match, then fall back to the relative path.
	base := filepath.Base(path)
	if score, ok := subsequence(base, needle, offsets, len(path)-len(base)); ok {
		return score + 100 - strings.Count(path, string(filepath.Separator)), true
	}
	return subsequence(path, needle, offsets, 0)
}

func subsequence(text string, needle []rune, offsets []int, start int) (int, bool) {
	score, matched := 0, 0
	consecutive := false
	for i, r := range text {
		if unicode.ToLower(r) != needle[matched] {
			consecutive = false
			score--
			continue
		}
		if i == 0 || consecutive {
			score += 8
		}
		consecutive = true
		if offsets != nil {
			offsets[matched] = start + i
		}
		matched++
		if matched == len(needle) {
			if i+utf8.RuneLen(r) == len(text) {
				score += 4
			}
			return score, true
		}
	}
	return 0, false
}
