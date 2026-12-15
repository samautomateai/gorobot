package running

import (
	"fmt"
	"sort"
	"strings"
)

// This file ports the parts of Python's difflib and Robot Framework's
// RecommendationFinder that produce "Did you mean:" suggestions. The
// algorithms follow CPython exactly so suggestions and their order match.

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
func closeMatches(word string, possibilities []string, n int, cutoff float64) []string {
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

// recommendations is RecommendationFinder.find.
func recommendations(name string, candidates []string, normalizer func(string) string, maxMatches int) []string {
	if name == "" || len(candidates) == 0 {
		return nil
	}
	if normalizer == nil {
		normalizer = normalizeName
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
	for _, m := range closeMatches(normName, keys, maxMatches, cutoff) {
		out = append(out, normCands[m]...)
	}
	return out
}

// formatRecommendations is RecommendationFinder.format.
func formatRecommendations(message string, recs []string) string {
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

// normalizeName is robot.utils.normalize with default arguments: lower case
// and whitespace removed.
func normalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// keywordCandidates mirrors KeywordRecommendationFinder._get_candidates:
// full names mapped to the names used for similarity.
func (r *Runner) keywordCandidates(useFullName bool) (map[string]string, []string) {
	type owned struct{ owner, name string }
	var names []owned
	ns := r.ns
	if ns == nil {
		return nil, nil
	}
	for _, k := range ns.keywords {
		names = append(names, owned{"", k.Name})
	}
	libs := ns.libraries
	hasBuiltin := false
	for _, l := range libs {
		hasBuiltin = hasBuiltin || l == r.builtin
	}
	if !hasBuiltin && r.builtin != nil {
		libs = append([]*Library{r.builtin}, libs...)
	}
	for _, l := range libs {
		for _, k := range l.Keywords {
			names = append(names, owned{l.Name, k.Name})
		}
	}
	for _, rf := range ns.resources {
		for _, k := range rf.Keywords {
			names = append(names, owned{rf.Name, k.Name})
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i].owner != names[j].owner {
			return names[i].owner < names[j].owner
		}
		return names[i].name < names[j].name
	})
	cands := map[string]string{}
	var keys []string
	for _, n := range names {
		full := n.name
		if n.owner != "" {
			full = n.owner + "." + n.name
		}
		if _, ok := cands[full]; !ok {
			keys = append(keys, full)
		}
		if useFullName {
			cands[full] = full
		} else {
			cands[full] = n.name
		}
	}
	return cands, keys
}

// noKeywordMessage is Namespace._raise_no_keyword_found's message.
func (r *Runner) noKeywordMessage(name string) string {
	if strings.ToUpper(strings.Trim(name, ": ")) == "FOR" {
		return fmt.Sprintf("Support for the old FOR loop syntax has been removed. Replace '%s' with 'FOR', end the loop with 'END', and remove escaping backslashes.", name)
	}
	if name == `\` {
		return `No keyword with name '\' found. If it is used inside a for loop, remove escaping backslashes and end the loop with 'END'.`
	}
	message := fmt.Sprintf("No keyword with name '%s' found.", name)
	cands, keys := r.keywordCandidates(strings.Contains(name, "."))
	norm := func(s string) string {
		if v, ok := cands[s]; ok {
			s = v
		}
		return strings.ReplaceAll(normalizeName(s), "_", "")
	}
	if recs := recommendations(name, keys, norm, 10); len(recs) > 0 {
		return formatRecommendations(message, recs)
	}
	if name == "" {
		return message
	}
	// RecommendationFinder._check_missing_argument_separator
	nn := norm(name)
	sorted := append([]string(nil), keys...)
	sort.Strings(sorted)
	seen := map[string]bool{}
	var normKeys []string
	groups := map[string][]string{}
	for _, k := range sorted {
		nk := norm(k)
		if !seen[nk] {
			seen[nk] = true
			normKeys = append(normKeys, nk)
		}
		groups[nk] = append(groups[nk], k)
	}
	var matches []string
	for _, nk := range normKeys {
		if strings.HasPrefix(nn, nk) {
			matches = append(matches, groups[nk]...)
		}
	}
	if len(matches) == 0 {
		return message
	}
	return fmt.Sprintf("%s Did you try using keyword %s and forgot to use enough whitespace between keyword and arguments?", message, seq2strSep(matches, " or "))
}

// seq2strSep is robot.utils.seq2str with quote "'", sep ", " and lastsep.
func seq2strSep(items []string, lastSep string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "'" + s + "'"
	}
	if len(q) == 1 {
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + lastSep + q[len(q)-1]
}
