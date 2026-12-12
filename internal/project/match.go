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
		score, ok := rank(file.Path, needle)
		if !ok {
			continue
		}
		total++
		h := hit{file, score}
		i, _ := slices.BinarySearchFunc(best, h, compare)
		if i < limit {
			best = slices.Insert(best, i, h)
			best = best[:min(len(best), limit)]
		}
	}
	out := make([]Item, len(best))
	for i, h := range best {
		out[i] = h.item
	}
	return out, total
}

func rank(path string, needle []rune) (int, bool) {
	if len(needle) == 0 {
		return -strings.Count(path, string(filepath.Separator)), true
	}
	// Prefer a filename match, then fall back to the relative path.
	base := filepath.Base(path)
	if score, ok := subsequence(base, needle); ok {
		return score + 100 - strings.Count(path, string(filepath.Separator)), true
	}
	return subsequence(path, needle)
}

func subsequence(text string, needle []rune) (int, bool) {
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
