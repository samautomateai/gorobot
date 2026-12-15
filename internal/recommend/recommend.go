// Package recommend ports the parts of Python's difflib and Robot
// Framework's RecommendationFinder that produce "Did you mean:" suggestions.
// The algorithms follow CPython exactly so suggestions and their order match.
package recommend

import (
	"sort"
	"strings"
)

// seqMatcher is difflib.SequenceMatcher without junk handling. Autojunk only
// applies to sequences of 200+ items, which recommendations never reach, and
// is implemented anyway for fidelity.
type seqMatcher struct {
	a, b []rune
	b2j  map[rune][]int
}

func newSeqMatcher(a, b string) *seqMatcher {
	m := &seqMatcher{a: []rune(a), b: []rune(b), b2j: map[rune][]int{}}
	for i, c := range m.b {
		m.b2j[c] = append(m.b2j[c], i)
	}
	n := len(m.b)
	if n >= 200 {
		ntest := n/100 + 1
		for c, idx := range m.b2j {
			if len(idx) > ntest {
				delete(m.b2j, c)
			}
		}
	}
	return m
}

func (m *seqMatcher) findLongestMatch(alo, ahi, blo, bhi int) (int, int, int) {
	besti, bestj, bestsize := alo, blo, 0
	j2len := map[int]int{}
	for i := alo; i < ahi; i++ {
		newj2len := map[int]int{}
		for _, j := range m.b2j[m.a[i]] {
			if j < blo {
				continue
			}
			if j >= bhi {
				break
			}
			k := j2len[j-1] + 1
			newj2len[j] = k
			if k > bestsize {
				besti, bestj, bestsize = i-k+1, j-k+1, k
			}
		}
		j2len = newj2len
	}
	// There is no junk, so CPython's extension loops only grow matches over
	// popular elements removed by autojunk.
	for besti > alo && bestj > blo && m.a[besti-1] == m.b[bestj-1] {
		besti, bestj, bestsize = besti-1, bestj-1, bestsize+1
	}
	for besti+bestsize < ahi && bestj+bestsize < bhi && m.a[besti+bestsize] == m.b[bestj+bestsize] {
		bestsize++
	}
	return besti, bestj, bestsize
}

func (m *seqMatcher) matches() int {
	type span struct{ alo, ahi, blo, bhi int }
	queue := []span{{0, len(m.a), 0, len(m.b)}}
	total := 0
	for len(queue) > 0 {
		s := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		i, j, k := m.findLongestMatch(s.alo, s.ahi, s.blo, s.bhi)
		if k == 0 {
			continue
		}
		total += k
		if s.alo < i && s.blo < j {
			queue = append(queue, span{s.alo, i, s.blo, j})
		}
		if i+k < s.ahi && j+k < s.bhi {
			queue = append(queue, span{i + k, s.ahi, j + k, s.bhi})
		}
	}
	return total
}

func ratioOf(matches, length int) float64 {
	if length == 0 {
		return 1
	}
	return 2 * float64(matches) / float64(length)
}

func (m *seqMatcher) ratio() float64 { return ratioOf(m.matches(), len(m.a)+len(m.b)) }

func (m *seqMatcher) quickRatio() float64 {
	full := map[rune]int{}
	for _, c := range m.b {
		full[c]++
	}
	avail := map[rune]int{}
	matches := 0
	for _, c := range m.a {
		n, ok := avail[c]
		if !ok {
			n = full[c]
		}
		avail[c] = n - 1
		if n > 0 {
			matches++
		}
	}
	return ratioOf(matches, len(m.a)+len(m.b))
}

func (m *seqMatcher) realQuickRatio() float64 {
	la, lb := len(m.a), len(m.b)
	return ratioOf(min(la, lb), la+lb)
}

// closeMatches is difflib.get_close_matches.
func CloseMatches(word string, possibilities []string, n int, cutoff float64) []string {
	type scored struct {
		score float64
		x     string
	}
	var result []scored
	for _, x := range possibilities {
		// SequenceMatcher(None, x, word): a is the candidate, b is the word.
		s := newSeqMatcher(x, word)
		if s.realQuickRatio() >= cutoff && s.quickRatio() >= cutoff {
			if r := s.ratio(); r >= cutoff {
				result = append(result, scored{r, x})
			}
		}
	}
	// heapq.nlargest compares (score, x) tuples.
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].score != result[j].score {
			return result[i].score > result[j].score
		}
		return result[i].x > result[j].x
	})
	if len(result) > n {
		result = result[:n]
	}
	out := make([]string, len(result))
	for i, r := range result {
		out[i] = r.x
	}
	return out
}

// Find is RecommendationFinder.find.
func Find(name string, candidates []string, normalizer func(string) string, maxMatches int) []string {
	if name == "" || len(candidates) == 0 {
		return nil
	}
	if normalizer == nil {
		normalizer = NormalizeName
	}
	normName := normalizer(name)
	sorted := append([]string(nil), candidates...)
	sort.Strings(sorted)
	normCands := map[string][]string{}
	var keys []string
	for _, c := range sorted {
		nc := normalizer(c)
		if _, ok := normCands[nc]; !ok {
			keys = append(keys, nc)
		}
		normCands[nc] = append(normCands[nc], c)
	}
	cutoff := min(0.5+float64(len([]rune(normName)))*0.03, 0.85)
	var out []string
	for _, m := range CloseMatches(normName, keys, maxMatches, cutoff) {
		out = append(out, normCands[m]...)
	}
	return out
}

// Format is RecommendationFinder.format.
func Format(message string, recs []string) string {
	if len(recs) == 0 {
		return message
	}
	var b strings.Builder
	b.WriteString(message)
	b.WriteString(" Did you mean:")
	for _, r := range recs {
		b.WriteString("\n    ")
		b.WriteString(r)
	}
	return b.String()
}

// NormalizeName is robot.utils.normalize with default arguments: lower case
// and whitespace removed.
func NormalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}
