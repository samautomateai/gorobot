package running

import (
	"regexp"
	"sort"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

// normalizeTags is robot.model.Tags: empty and NONE tags are dropped,
// duplicates (ignoring case, spaces and underscores) removed and the
// result sorted by the normalized names.
func normalizeTags(tags []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range tags {
		n := normName(t)
		if n == "" || n == "none" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return normName(out[i]) < normName(out[j]) })
	return out
}

// addTags is Tags.add: with removeNegated, tags like -pattern remove the
// matching existing tags instead of being added.
func addTags(existing, tags []string, removeNegated bool) []string {
	tags = normalizeTags(tags)
	if removeNegated {
		var patterns, kept []string
		for _, t := range tags {
			if strings.HasPrefix(t, "-") {
				patterns = append(patterns, t[1:])
			} else {
				kept = append(kept, t)
			}
		}
		if len(patterns) > 0 {
			var remaining []string
			for _, e := range existing {
				if !matchAnyTagPattern(patterns, e) {
					remaining = append(remaining, e)
				}
			}
			existing, tags = remaining, kept
		}
	}
	return normalizeTags(append(append([]string{}, existing...), tags...))
}

func matchAnyTagPattern(patterns []string, tag string) bool {
	for _, p := range patterns {
		if MatchTagPattern(p, []string{tag}) {
			return true
		}
	}
	return false
}

// staticTags are the test's tags as TestCaseBuilder creates them: Test Tags,
// then own [Tags] (where -pattern removes tags) or Default Tags. Variables
// are not resolved yet.
func staticTags(s *Suite, t *Test) []string {
	tags := normalizeTags(s.TestTags)
	if t.Tags != nil {
		return addTags(tags, t.Tags, true)
	}
	return addTags(tags, s.DefaultTags, false)
}

// computeTags resolves variables in the static tags like
// SuiteRunner._resolve_setting (replace_list ignoring errors).
func (r *Runner) computeTags(t *Test) []string {
	return normalizeTags(replaceListIgnoringErrors(r.res, staticTags(r.suiteModel, t)))
}

// replaceListIgnoringErrors is Variables.replace_list(ignore_errors=True)
// with the items converted to strings.
func replaceListIgnoringErrors(res *variables.Resolver, items []string) []string {
	var out []string
	for _, it := range items {
		if m, ok := variables.Search(it, 0); ok && m.Identifier == '@' && m.Start == 0 && m.End == len(it) {
			if values, err := res.ReplaceList([]string{it}); err == nil {
				for _, v := range values {
					out = append(out, pyexpr.Str(v))
				}
				continue
			}
		}
		out = append(out, res.ReplaceStringIgnoreErrors(it))
	}
	return out
}

var (
	docHasTags   = regexp.MustCompile(`(?i)(^|\n)Tags:`)
	docHeaderRe  = regexp.MustCompile(`(?i)^[*_]*(args|arguments|parameters|returns|return|yields|raises|raise|tags)[*_]*::?[*_]*(\s+(.*))?$`)
	docSpaceOnly = func(s string) bool { return s != "" && strings.TrimSpace(s) == "" }
)

// docTags returns tags from the Tags sections of a docstring like
// robot.running.docstringparser. warn is called when a Tags header is not
// preceded by an empty row.
func docTags(doc string, warn func()) []string {
	if !docHasTags.MatchString(doc) {
		return nil
	}
	var tags []string
	name, body := "", []string(nil)
	flush := func() {
		if strings.EqualFold(name, "tags") {
			for _, t := range strings.Split(strings.Join(body, " "), ",") {
				if t = strings.TrimSpace(t); t != "" {
					tags = append(tags, t)
				}
			}
		}
	}
	canStart := true
	for _, line := range strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n") {
		header, inline := "", ""
		if m := docHeaderRe.FindStringSubmatch(line); m != nil {
			switch {
			case canStart:
				header, inline = m[1], m[3]
			case strings.EqualFold(m[1], "tags"):
				if warn != nil {
					warn()
				}
				header, inline = m[1], m[3]
			}
		}
		accepts := name == "" || line == "" || docSpaceOnly(firstRunes(line, 2))
		switch {
		case header != "":
			flush()
			name, body = header, []string{inline}
		case accepts:
			body = append(body, line)
		default:
			flush()
			name, body = "", []string{line}
		}
		canStart = name != "" || strings.TrimSpace(line) == ""
	}
	flush()
	return tags
}

func firstRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// shortDoc is robot.utils.getshortdoc: the first paragraph.
func shortDocParagraph(doc string) string {
	var lines []string
	for _, line := range strings.Split(doc, "\n") {
		if strings.TrimSpace(line) == "" {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
