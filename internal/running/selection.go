package running

import (
	"strings"
)

// MatchTagPattern is robot.model.TagPattern.match: NOT has the lowest
// precedence, then OR and AND (or the deprecated &). Matching ignores case,
// spaces and underscores and supports glob wildcards.
func MatchTagPattern(pattern string, tags []string) bool {
	normalized := make([]string, len(tags))
	for i, t := range tags {
		normalized[i] = normName(t)
	}
	return matchTagPattern(pattern, normalized)
}

func matchTagPattern(pattern string, tags []string) bool {
	if strings.Contains(pattern, "NOT") {
		parts := strings.Split(" "+pattern+" ", "NOT")
		if first := parts[0]; normName(first) != "" && !matchTagPattern(first, tags) {
			return false
		}
		for _, p := range parts[1:] {
			if matchTagPattern(p, tags) {
				return false
			}
		}
		return true
	}
	if strings.Contains(pattern, "OR") {
		for _, p := range strings.Split(" "+pattern+" ", "OR") {
			if matchTagPattern(p, tags) {
				return true
			}
		}
		return false
	}
	pattern = strings.ReplaceAll(pattern, "&", " AND ")
	if strings.Contains(pattern, "AND") {
		for _, p := range strings.Split(" "+pattern+" ", "AND") {
			if !matchTagPattern(p, tags) {
				return false
			}
		}
		return true
	}
	np := normName(pattern)
	for _, t := range tags {
		if globMatch(np, t, false) {
			return true
		}
	}
	return false
}

func matchName(patterns []string, names ...string) bool {
	for _, p := range patterns {
		for _, n := range names {
			if globMatch(p, n, true) {
				return true
			}
		}
	}
	return false
}

// filter removes tests that are not selected by options.
func (r *Runner) filter(s *Suite) {
	o := r.opts
	if len(o.Include) == 0 && len(o.Exclude) == 0 && len(o.Tests) == 0 && len(o.Suites) == 0 {
		removeExcludedByTag(s)
		return
	}
	r.filterSuite(s, len(o.Suites) == 0)
}

// removeExcludedByTag drops tests tagged robot:exclude, which are excluded
// even without selection options.
func removeExcludedByTag(s *Suite) {
	kept := s.Tests[:0:0]
	for _, t := range s.Tests {
		if !hasTag(staticTags(s, t), "robot:exclude") {
			kept = append(kept, t)
		}
	}
	s.Tests = kept
	for _, c := range s.Suites {
		removeExcludedByTag(c)
	}
}

func (r *Runner) filterSuite(s *Suite, suiteSelected bool) {
	o := r.opts
	if !suiteSelected && matchSuite(o.Suites, s) {
		suiteSelected = true
	}
	var kept []*Test
	for _, t := range s.Tests {
		long := s.LongName() + "." + t.Name
		if !suiteSelected {
			continue
		}
		if len(o.Tests) > 0 && !matchName(o.Tests, t.Name, long) {
			continue
		}
		tags := staticTags(s, t)
		if len(o.Include) > 0 && !anyTag(tags, o.Include) {
			continue
		}
		if len(o.Exclude) > 0 && anyTag(tags, o.Exclude) {
			continue
		}
		if hasTag(tags, "robot:exclude") {
			continue
		}
		kept = append(kept, t)
	}
	s.Tests = kept
	var children []*Suite
	for _, c := range s.Suites {
		r.filterSuite(c, suiteSelected)
		if c.TestCount() > 0 {
			children = append(children, c)
		}
	}
	s.Suites = children
}

func matchSuite(patterns []string, s *Suite) bool {
	for _, p := range patterns {
		if globMatch(p, s.Name, true) || globMatch(p, s.LongName(), true) {
			return true
		}
		// Patterns like Parent.Child match the end of the long name.
		if strings.Contains(p, ".") && globMatch("*."+p, s.LongName(), true) {
			return true
		}
	}
	return false
}
