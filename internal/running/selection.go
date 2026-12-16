package running

import (
	"strings"
)

// MatchTagPattern evaluates a tag pattern (with AND, OR, NOT and wildcards)
// against a set of tags.
func MatchTagPattern(pattern string, tags []string) bool {
	for _, alt := range splitOperator(pattern, "OR") {
		if matchAnd(alt, tags) {
			return true
		}
	}
	return false
}

func splitOperator(s, op string) []string {
	var parts []string
	rest := s
	sep := op
	for {
		i := strings.Index(rest, sep)
		if i < 0 {
			parts = append(parts, strings.TrimSpace(rest))
			return parts
		}
		parts = append(parts, strings.TrimSpace(rest[:i]))
		rest = rest[i+len(sep):]
	}
}

func matchAnd(pattern string, tags []string) bool {
	notParts := splitOperator(pattern, "NOT")
	must := notParts[0]
	if must != "" {
		for _, p := range splitOperator(must, "AND") {
			if !matchSingle(p, tags) {
				return false
			}
		}
	}
	for _, n := range notParts[1:] {
		allMatch := true
		for _, p := range splitOperator(n, "AND") {
			if !matchSingle(p, tags) {
				allMatch = false
				break
			}
		}
		if allMatch {
			return false
		}
	}
	return must != "" || len(notParts) > 1
}

func matchSingle(pattern string, tags []string) bool {
	for _, t := range tags {
		if globMatch(pattern, t, true) {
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

func staticTags(s *Suite, t *Test) []string {
	var tags []string
	tags = append(tags, s.TestTags...)
	if t.Tags != nil {
		tags = append(tags, t.Tags...)
	} else {
		tags = append(tags, s.DefaultTags...)
	}
	return tags
}
