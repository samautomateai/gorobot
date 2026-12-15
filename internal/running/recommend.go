package running

import (
	"fmt"
	"sort"
	"strings"

	"github.com/samautomateai/gorobot/internal/recommend"
)

func recommendations(name string, candidates []string, normalizer func(string) string, maxMatches int) []string {
	return recommend.Find(name, candidates, normalizer, maxMatches)
}

func formatRecommendations(message string, recs []string) string {
	return recommend.Format(message, recs)
}

func normalizeName(s string) string { return recommend.NormalizeName(s) }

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
