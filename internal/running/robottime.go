package running

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// This file ports robot.utils.robottime helpers that work with float
// seconds: timestr_to_secs(round_to=None), secs_to_timestr and
// elapsed_time_to_string(seconds=True).

var timerRe = regexp.MustCompile(`^([+-])?(\d+:)?(\d+):(\d+)(\.\d+)?$`)

// TimestrToSecs is timestr_to_secs(value, round_to=None).
func TimestrToSecs(v any) (float64, error) {
	switch x := v.(type) {
	case *pyexpr.Timedelta:
		return float64(x.Micros) / 1e6, nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case int64:
		return float64(x), nil
	case float64:
		return x, nil
	case string:
		if f, ok := pyFloat(x); ok {
			return f, nil
		}
		if secs, ok := timerToSecs(x); ok {
			return secs, nil
		}
		if secs, ok := timeStringToSecs(x); ok {
			return secs, nil
		}
	}
	return 0, failf("ValueError: Invalid time string '%s'.", pyexpr.Str(v))
}

// pyFloat is Python's float() for strings.
func pyFloat(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	if t == "" || strings.HasPrefix(strings.ToLower(strings.TrimLeft(t, "+-")), "0x") {
		return 0, false
	}
	if strings.Contains(t, "_") {
		if strings.Contains(t, "__") || strings.HasPrefix(t, "_") || strings.HasSuffix(t, "_") {
			return 0, false
		}
		t = strings.ReplaceAll(t, "_", "")
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return f, true
		}
		return 0, false
	}
	return f, true
}

func timerToSecs(s string) (float64, bool) {
	m := timerRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	mins, _ := strconv.ParseFloat(m[3], 64)
	secs, _ := strconv.ParseFloat(m[4], 64)
	total := mins*60 + secs
	if m[2] != "" {
		h, _ := strconv.ParseFloat(m[2][:len(m[2])-1], 64)
		total += h * 3600
	}
	if m[5] != "" {
		frac, _ := strconv.ParseFloat(m[5][1:], 64)
		total += frac / math.Pow(10, float64(len(m[5])-1))
	}
	if m[1] == "-" {
		total = -total
	}
	return total, true
}

var timeSpecifiers = []struct {
	spec    string
	aliases []string
}{
	{"n", []string{"nanosecond", "ns"}},
	{"u", []string{"microsecond", "us", "μs"}},
	{"M", []string{"millisecond", "millisec", "millis", "msec", "ms"}},
	{"s", []string{"second", "sec"}},
	{"m", []string{"minute", "min"}},
	{"h", []string{"hour"}},
	{"d", []string{"day"}},
	{"w", []string{"week"}},
}

func normalizeTimestr(s string) (string, bool) {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	if s == "" {
		return "", false
	}
	var seen []string
	for _, sp := range timeSpecifiers {
		var all []string
		for _, a := range sp.aliases {
			if !strings.HasSuffix(a, "s") {
				all = append(all, a+"s")
			}
		}
		all = append(all, sp.aliases...)
		for _, a := range all {
			s = strings.ReplaceAll(s, a, sp.spec)
		}
		if strings.Contains(s, sp.spec) {
			seen = append(seen, sp.spec)
		}
	}
	for _, sp := range seen {
		if strings.Count(s, sp) > 1 {
			return "", false
		}
	}
	return s, true
}

func timeStringToSecs(s string) (float64, bool) {
	s, ok := normalizeTimestr(s)
	if !ok {
		return 0, false
	}
	sign := 1.0
	if s[0] == '-' {
		sign, s = -1, s[1:]
	}
	factors := map[rune]float64{'n': 1e9, 'u': 1e6, 'M': 1e3, 's': 1, 'm': 60, 'h': 3600, 'd': 86400, 'w': 7 * 86400}
	values := map[rune]float64{}
	var temp []rune
	for _, c := range s {
		if _, isSpec := factors[c]; isSpec {
			v, ok := pyFloat(string(temp))
			if !ok {
				return 0, false
			}
			values[c] = v
			temp = nil
			continue
		}
		temp = append(temp, c)
	}
	if len(temp) > 0 {
		return 0, false
	}
	// The same operations and order as Robot Framework for equal floats.
	total := values['n']/factors['n'] + values['u']/factors['u'] + values['M']/factors['M'] + values['s'] +
		values['m']*60 + values['h']*60*60 + values['d']*60*60*24 + values['w']*60*60*24*7
	return sign * total, true
}

// SecsToTimestrFloat is secs_to_timestr for float seconds.
func SecsToTimestrFloat(secs float64, compact bool) (string, error) {
	if math.IsInf(secs, 0) || math.IsNaN(secs) {
		return "", failf("ValueError: Cannot convert '%s' to time string.", pyexpr.Repr(secs))
	}
	sign := ""
	if secs < 0 {
		sign, secs = "- ", -secs
	}
	isecs := int64(secs)
	millis := int64(math.RoundToEven((secs - float64(isecs)) * 1000))
	if millis >= 1000 {
		isecs, millis = isecs+1, 0
	}
	var parts []string
	add := func(v int64, short, long string) {
		if v == 0 {
			return
		}
		if compact {
			parts = append(parts, fmt.Sprintf("%d%s", v, short))
			return
		}
		plural := "s"
		if v == 1 {
			plural = ""
		}
		parts = append(parts, fmt.Sprintf("%d %s%s", v, long, plural))
	}
	add(isecs/86400, "d", "day")
	add(isecs/3600%24, "h", "hour")
	add(isecs/60%60, "min", "minute")
	add(isecs%60, "s", "second")
	add(millis, "ms", "millisecond")
	if len(parts) == 0 {
		if compact {
			return "0s", nil
		}
		return "0 seconds", nil
	}
	return sign + strings.Join(parts, " "), nil
}

// ElapsedTimeToString is elapsed_time_to_string(secs, include_millis,
// seconds=True).
func ElapsedTimeToString(secs float64, includeMillis bool) (string, error) {
	if math.IsInf(secs, 0) || math.IsNaN(secs) {
		return "", failf("ValueError: Cannot convert '%s' to time string.", pyexpr.Repr(secs))
	}
	prefix := ""
	if secs < 0 {
		prefix, secs = "-", -secs
	}
	if includeMillis {
		secs = math.RoundToEven(secs*1000) / 1000
		isecs := int64(secs)
		millis := int64(math.RoundToEven((secs - float64(isecs)) * 1000))
		return fmt.Sprintf("%s%02d:%02d:%02d.%03d", prefix, isecs/3600, isecs/60%60, isecs%60, millis), nil
	}
	isecs := int64(math.RoundToEven(secs))
	return fmt.Sprintf("%s%02d:%02d:%02d", prefix, isecs/3600, isecs/60%60, isecs%60), nil
}
