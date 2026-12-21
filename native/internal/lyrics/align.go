package lyrics

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// Lines of the same song from two sources rarely keep the same times: one
// source's upload may open a second or three later than the other's, and
// NetEase's own word-timed lyrics can start a line two seconds before its
// line-timed ones. Pairing them by time alone, within a second and a half,
// lost most of a song's translations to an offset of that much, and put
// others under the wrong lines past it (#221). They are paired by their
// words instead, where the words are the same, and only the rest by time,
// moved by how far apart the sources run.

// textKey is a line's words as compared across sources: lower case, half
// width, without spaces or punctuation.
func textKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0xff01 && r <= 0xff5e { // full width ASCII
			r -= 0xfee0
		}
		r = unicode.ToLower(r)
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sameWordsReach is how far apart, once moved by the sources' offset, two
// lines of the same words may be and still be the same line: a chorus sung
// again is further.
const sameWordsReach = 5 * time.Second

// align pairs each line of from with a line of to, or -1: by their words
// where they are the same, then by time, moved by the offset between the
// two. A line of to is paired once at most. matched counts the lines
// paired by their words, of those of from with any.
func align(to, from []Line) (pair []int, matched, worded int) {
	pair = make([]int, len(from))
	for i := range pair {
		pair[i] = -1
	}
	toKeys := make([]string, len(to))
	count := map[string]int{}
	for j, l := range to {
		toKeys[j] = textKey(l.Text)
		count[toKeys[j]]++
	}
	fromKeys := make([]string, len(from))
	fromCount := map[string]int{}
	for i, l := range from {
		fromKeys[i] = textKey(l.Text)
		fromCount[fromKeys[i]]++
	}
	// The offset, from the lines sung once in each.
	var gaps []time.Duration
	for i, k := range fromKeys {
		if k == "" || fromCount[k] != 1 || count[k] != 1 {
			continue
		}
		j := slices.Index(toKeys, k)
		gaps = append(gaps, to[j].At-from[i].At)
	}
	var offset time.Duration
	if len(gaps) > 0 {
		slices.Sort(gaps)
		offset = gaps[len(gaps)/2]
	}
	taken := make([]bool, len(to))
	closest := func(at time.Duration, reach time.Duration, same func(j int) bool) int {
		best, bestGap := -1, reach
		for j := range to {
			if taken[j] || !same(j) {
				continue
			}
			gap := to[j].At - at
			if gap < 0 {
				gap = -gap
			}
			if gap < bestGap {
				best, bestGap = j, gap
			}
		}
		return best
	}
	for i, k := range fromKeys {
		if k == "" {
			continue
		}
		worded++
		if j := closest(from[i].At+offset, sameWordsReach, func(j int) bool { return toKeys[j] == k }); j >= 0 {
			pair[i], taken[j] = j, true
			matched++
		}
	}
	for i := range from {
		if pair[i] >= 0 {
			continue
		}
		if j := closest(from[i].At+offset, 1500*time.Millisecond, func(int) bool { return true }); j >= 0 {
			pair[i], taken[j] = j, true
		}
	}
	return pair, matched, worded
}

// Agrees reports whether more, lyrics found elsewhere, are of the song
// from has the lyrics of: a third of from's lines at least are found in
// them. Ones that are not, of another song or another version, would show
// the wrong words and take NetEase's translations to the wrong lines.
// Without lines of from to go by, they are taken as they are.
func Agrees(more, from []Line) bool {
	_, matched, worded := align(more, from)
	return worded < 6 || matched*3 >= worded
}
