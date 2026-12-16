package running

import (
	"fmt"
	"strings"

	"github.com/samautomateai/gorobot/internal/syntax"
)

// settingsContext mirrors robot.parsing.lexer.settings: which settings are
// valid where, their aliases, and which may be used repeatedly.
type settingsContext struct {
	names   []string
	aliases map[string]string
	notHere string
}

var (
	multiUseSettings    = map[string]bool{"Metadata": true, "Library": true, "Resource": true, "Variables": true}
	singleValueSettings = map[string]bool{"Resource": true, "Test Timeout": true, "Test Template": true, "Timeout": true, "Template": true, "Name": true}

	fileAliases = map[string]string{"Force Tags": "Test Tags", "Task Tags": "Test Tags", "Task Setup": "Test Setup",
		"Task Teardown": "Test Teardown", "Task Template": "Test Template", "Task Timeout": "Test Timeout"}
	initAliases = map[string]string{"Force Tags": "Test Tags", "Task Tags": "Test Tags", "Task Setup": "Test Setup",
		"Task Teardown": "Test Teardown", "Task Timeout": "Test Timeout"}

	suiteSettings = settingsContext{names: []string{"Documentation", "Metadata", "Name", "Suite Setup", "Suite Teardown", "Test Setup",
		"Test Teardown", "Test Template", "Test Timeout", "Test Tags", "Default Tags", "Keyword Tags", "Library", "Resource", "Variables"},
		aliases: fileAliases, notHere: "Setting '%s' is not allowed in suite file."}
	initSettings = settingsContext{names: []string{"Documentation", "Metadata", "Name", "Suite Setup", "Suite Teardown", "Test Setup",
		"Test Teardown", "Test Timeout", "Test Tags", "Keyword Tags", "Library", "Resource", "Variables"},
		aliases: initAliases, notHere: "Setting '%s' is not allowed in suite initialization file."}
	resourceSettings = settingsContext{names: []string{"Documentation", "Keyword Tags", "Library", "Resource", "Variables"},
		notHere: "Setting '%s' is not allowed in resource file."}
	testSettings = settingsContext{names: []string{"Documentation", "Metadata", "Tags", "Setup", "Teardown", "Template", "Timeout"},
		notHere: "Setting '%s' is not allowed with tests or tasks."}
	keywordSettings = settingsContext{names: []string{"Documentation", "Arguments", "Setup", "Teardown", "Timeout", "Tags", "Return"},
		notHere: "Setting '%s' is not allowed with user keywords."}
)

func fileSettingsContext(kind string) settingsContext {
	switch kind {
	case "init":
		return initSettings
	case "resource":
		return resourceSettings
	}
	return suiteSettings
}

// settingChecker validates settings of one file, test or keyword.
type settingChecker struct {
	ctx  settingsContext
	seen map[string]bool
}

func newSettingChecker(ctx settingsContext) *settingChecker {
	return &settingChecker{ctx: ctx, seen: map[string]bool{}}
}

// check returns the canonical English setting name or an error message.
func (c *settingChecker) check(in syntax.Instruction) (string, string) {
	orig := in.Orig
	if orig == "" {
		orig = strings.Trim(in.Name, "[]")
	}
	name := strings.TrimSpace(in.Name)
	if strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
		name = strings.TrimSpace(name[1 : len(name)-1])
	}
	name = syntax.PyTitle(strings.Join(strings.Fields(name), " "))
	if alias, ok := c.ctx.aliases[name]; ok {
		name = alias
	}
	if !contains(c.ctx.names, name) {
		return "", c.nonExisting(orig, name)
	}
	if c.seen[name] && !multiUseSettings[name] {
		return "", fmt.Sprintf("Setting '%s' is allowed only once. Only the first value is used.", orig)
	}
	c.seen[name] = true
	if singleValueSettings[name] && len(in.Arguments) > 1 {
		return "", fmt.Sprintf("Setting '%s' accepts only one value, got %d.", orig, len(in.Arguments))
	}
	return name, ""
}

func (c *settingChecker) nonExisting(orig, name string) string {
	for _, ctx := range []settingsContext{suiteSettings, initSettings, resourceSettings, testSettings, keywordSettings} {
		if contains(ctx.names, name) {
			return fmt.Sprintf(c.ctx.notHere, orig)
		}
		if _, ok := ctx.aliases[name]; ok {
			return fmt.Sprintf(c.ctx.notHere, orig)
		}
	}
	candidates := append([]string(nil), c.ctx.names...)
	for a := range c.ctx.aliases {
		candidates = append(candidates, a)
	}
	return formatRecommendations(fmt.Sprintf("Non-existing setting '%s'.", orig), recommendations(name, candidates, nil, 10))
}
