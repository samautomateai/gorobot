package running

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/samautomateai/gorobot/internal/variables"
)

// This file ports robot.running.arguments.embedded: parsing keyword names
// with embedded arguments and matching keyword calls against them.

const variablePlaceholder = "robot-834d5d70-239e-43f6-97fb-902acf41625b"

// EmbeddedArgs describes a keyword name containing ${arguments}.
type EmbeddedArgs struct {
	re     *regexp.Regexp
	Args   []string
	Types  []string // "" when the argument has no type
	Custom map[string]string
}

// ParseEmbedded mirrors EmbeddedArguments.from_name. It returns nil when the
// name has no embedded arguments.
func ParseEmbedded(name string) (*EmbeddedArgs, error) {
	if !strings.Contains(name, "${") {
		return nil, nil
	}
	name = strings.Join(strings.Fields(name), " ")
	e := &EmbeddedArgs{Custom: map[string]string{}}
	var parts strings.Builder
	after := name
	pos := 0
	for {
		m, ok := searchIdentifier(name, pos, '$')
		if !ok {
			break
		}
		arg, typ, pattern, hasPattern := parseEmbeddedArg(m.Base)
		if typ != "" {
			if _, err := TypeFromVariable('$', typ); err != nil {
				return nil, fmt.Errorf("Invalid embedded argument '%s': %s", name[m.Start:m.End], err.Error()) //lint:ignore ST1005 Robot Framework message
			}
		}
		e.Args = append(e.Args, arg)
		e.Types = append(e.Types, typ)
		if hasPattern {
			e.Custom[arg] = pattern
			pattern = formatCustomRegexp(pattern)
		} else {
			pattern = ".*?"
		}
		parts.WriteString(pyEscape(name[pos:m.Start]))
		parts.WriteString("(" + pattern + ")")
		after = name[m.End:]
		pos = m.End
	}
	if len(e.Args) == 0 {
		return nil, nil
	}
	parts.WriteString(pyEscape(after))
	re, err := regexp.Compile("(?is)^(?:" + parts.String() + ")$")
	if err != nil {
		return nil, fmt.Errorf("Compiling embedded arguments regexp failed: %v", err) //lint:ignore ST1005 Robot Framework message
	}
	e.re = re
	return e, nil
}

// searchIdentifier finds the next variable whose identifier is id, skipping
// variables with other identifiers (VariableMatches(identifiers=id)).
func searchIdentifier(s string, start int, id byte) (variables.Match, bool) {
	for start < len(s) {
		m, ok := variables.Search(s, start)
		if !ok {
			return m, false
		}
		if m.Identifier == id && len(m.Items) == 0 {
			return m, true
		}
		start = m.Start + 1
	}
	return variables.Match{}, false
}

var typedEmbedded = regexp.MustCompile(`^([^:]+): ([^:]+)(:(.*))?$`)

// parseEmbeddedArg is EmbeddedArgumentParser._parse_arg.
func parseEmbeddedArg(arg string) (name, typ, pattern string, hasPattern bool) {
	if !strings.Contains(arg, ":") {
		return arg, "", "", false
	}
	if m := typedEmbedded.FindStringSubmatch(arg); m != nil {
		return m[1], m[2], m[4], m[3] != ""
	}
	name, pattern, _ = strings.Cut(arg, ":")
	return name, "", pattern, true
}

var inlineFlag = regexp.MustCompile(`^\(\?[aiLmsux]+(-[imsx]+)?\)`)
var escapedCurly = regexp.MustCompile(`(\\+)([{}])`)

// formatCustomRegexp is EmbeddedArgumentParser._format_custom_regexp.
func formatCustomRegexp(pattern string) string {
	if loc := inlineFlag.FindStringIndex(pattern); loc != nil {
		pattern = pattern[loc[1]:]
	}
	pattern = makeGroupsNonCapturing(pattern)
	pattern = escapedCurly.ReplaceAllStringFunc(pattern, func(m string) string {
		backslashes := len(m) - 1
		return strings.Repeat(`\`, backslashes/2*2) + m[len(m)-1:]
	})
	pattern = strings.ReplaceAll(pattern, `\\`, `\\\\`)
	return pattern + `|=` + variablePlaceholder + `-\d+=`
}

// makeGroupsNonCapturing mirrors re.sub(r"(?<!\\)\((.*?)\)", r"(?:\1)", p).
func makeGroupsNonCapturing(p string) string {
	var b strings.Builder
	i := 0
	for i < len(p) {
		if p[i] == '(' && (i == 0 || p[i-1] != '\\') {
			if j := strings.IndexByte(p[i+1:], ')'); j >= 0 {
				b.WriteString("(?:" + p[i+1:i+1+j] + ")")
				i += j + 2
				continue
			}
		}
		b.WriteByte(p[i])
		i++
	}
	return b.String()
}

// pyEscape is re.escape followed by RF's replacement of escaped spaces with
// \s: literal text matches case-insensitively and spaces match whitespace.
func pyEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ':
			b.WriteString(`\s`)
		case strings.ContainsRune(`\.+*?()|[]{}^$`, r):
			b.WriteRune('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Parse returns the embedded argument values from a keyword call name, or
// false when it does not match. Variables in the name are replaced with
// placeholders first so that they match any custom pattern.
func (e *EmbeddedArgs) Parse(name string) ([]string, bool) {
	var b strings.Builder
	var phs []string
	pos := 0
	for pos < len(name) {
		m, ok := variables.Search(name, pos)
		if !ok {
			break
		}
		ph := "=" + variablePlaceholder + "-" + strconv.Itoa(len(phs)+1) + "="
		phs = append(phs, name[m.Start:m.End])
		b.WriteString(name[pos:m.Start])
		b.WriteString(ph)
		pos = m.End
	}
	b.WriteString(name[pos:])
	sub := e.re.FindStringSubmatch(b.String())
	if sub == nil {
		return nil, false
	}
	args := sub[1:]
	if len(phs) > 0 {
		for i, a := range args {
			for j, orig := range phs {
				a = strings.ReplaceAll(a, "="+variablePlaceholder+"-"+strconv.Itoa(j+1)+"=", orig)
			}
			args[i] = a
		}
	}
	return args, true
}

// Matches reports whether name matches the embedded arguments.
func (e *EmbeddedArgs) Matches(name string) bool {
	args, ok := e.Parse(name)
	return ok && len(args) > 0
}
