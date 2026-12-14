package stdlibs

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

func init() {
	running.RegisterLibrary("DateTime", func(r *running.Runner, args []any) (*running.Library, error) {
		return running.NewLibrary("DateTime", true, dateTimeKeywords()), nil
	})
}

var strftimeMap = map[byte]string{
	'Y': "2006", 'y': "06", 'm': "01", 'd': "02", 'H': "15", 'I': "03", 'M': "04", 'S': "05",
	'p': "PM", 'b': "Jan", 'B': "January", 'a': "Mon", 'A': "Monday", 'f': "000000", 'z': "-0700", 'Z': "MST", '%': "%",
}

// goLayout converts a strftime/strptime format to a Go time layout.
func goLayout(f string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' || i+1 >= len(f) {
			b.WriteByte(f[i])
			continue
		}
		i++
		l, ok := strftimeMap[f[i]]
		if !ok {
			return "", fmt.Errorf("unsupported directive %%%c", f[i])
		}
		b.WriteString(l)
	}
	return b.String(), nil
}

func strftime(t time.Time, f string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' || i+1 >= len(f) {
			b.WriteByte(f[i])
			continue
		}
		i++
		switch f[i] {
		case 'f':
			b.WriteString(fmt.Sprintf("%06d", t.Nanosecond()/1000))
		case 'j':
			b.WriteString(fmt.Sprintf("%03d", t.YearDay()))
		case 'w':
			b.WriteString(strconv.Itoa(int(t.Weekday())))
		default:
			l, ok := strftimeMap[f[i]]
			if !ok {
				return "", fmt.Errorf("unsupported directive %%%c", f[i])
			}
			b.WriteString(t.Format(l))
		}
	}
	return b.String(), nil
}

func parseDate(v any, dateFormat string) (time.Time, error) {
	switch x := v.(type) {
	case int64:
		return time.Unix(x, 0), nil
	case float64:
		sec, frac := math.Modf(x)
		return time.Unix(int64(sec), int64(math.Round(frac*1e9))), nil
	}
	s := strings.TrimSpace(pyexpr.Str(v))
	if dateFormat != "" {
		layout, err := goLayout(dateFormat)
		if err == nil {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				return t, nil
			}
		}
		return time.Time{}, fail("ValueError: time data '%s' does not match format '%s'", s, dateFormat)
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !strings.Contains(s, "-") {
		return parseDate(f, "")
	}
	// Normalise separators like RF: keep digits only for the timestamp format.
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if len(digits) >= 8 && len(digits) <= 20 {
		padded := digits + strings.Repeat("0", 20-len(digits))
		t, err := time.ParseInLocation("20060102150405", padded[:14], time.Local)
		if err == nil {
			micro, _ := strconv.Atoi(padded[14:20])
			return t.Add(time.Duration(micro) * time.Microsecond), nil
		}
	}
	return time.Time{}, fail("ValueError: Invalid timestamp '%s'.", s)
}

func roundMillis(t time.Time) time.Time { return t.Round(time.Millisecond) }

// roundSecond rounds half to even like Python's round().
func roundSecond(t time.Time) time.Time {
	base := t.Truncate(time.Second)
	frac := t.Sub(base)
	switch {
	case frac > 500*time.Millisecond:
		return base.Add(time.Second)
	case frac == 500*time.Millisecond && base.Unix()%2 != 0:
		return base.Add(time.Second)
	}
	return base
}

func formatDate(t time.Time, format string, excludeMillis bool) (any, error) {
	switch strings.ToLower(format) {
	case "timestamp", "":
		if excludeMillis {
			return roundSecond(t).Format("2006-01-02 15:04:05"), nil
		}
		return roundMillis(t).Format("2006-01-02 15:04:05.000"), nil
	case "epoch":
		secs := float64(t.UnixNano()) / 1e9
		if excludeMillis {
			return math.Round(secs), nil
		}
		return math.Round(secs*1000) / 1000, nil
	case "datetime":
		return roundMillis(t).Format("2006-01-02 15:04:05.000000"), nil
	}
	if excludeMillis {
		t = roundSecond(t)
	}
	s, err := strftime(t, format)
	if err != nil {
		return nil, fail("ValueError: %v", err)
	}
	return s, nil
}

func parseTimeValue(v any) (time.Duration, error) {
	switch x := v.(type) {
	case int64:
		return time.Duration(x) * time.Second, nil
	case float64:
		return time.Duration(x * float64(time.Second)), nil
	}
	s := pyexpr.Str(v)
	d, err := running.ParseTime(s)
	if err != nil {
		return 0, fail("ValueError: Invalid time string '%s'.", s)
	}
	return d, nil
}

func formatTimeValue(d time.Duration, format string, excludeMillis bool) (any, error) {
	secs := d.Seconds()
	if excludeMillis {
		secs = math.RoundToEven(secs)
	} else {
		secs = math.Round(secs*1000) / 1000
	}
	switch strings.ToLower(format) {
	case "number", "":
		if excludeMillis {
			return int64(secs), nil
		}
		return secs, nil
	case "verbose":
		return running.SecsToTimestr(time.Duration(secs * float64(time.Second))), nil
	case "compact":
		return compactTime(time.Duration(secs * float64(time.Second))), nil
	case "timer":
		neg := secs < 0
		a := math.Abs(secs)
		h := int64(a) / 3600
		m := int64(a) / 60 % 60
		sec := math.Mod(a, 60)
		var out string
		if excludeMillis {
			out = fmt.Sprintf("%02d:%02d:%02d", h, m, int64(sec))
		} else {
			out = fmt.Sprintf("%02d:%02d:%06.3f", h, m, sec)
		}
		if neg {
			out = "-" + out
		}
		return out, nil
	case "timedelta":
		return secs, nil
	}
	return nil, fail("ValueError: Unknown format '%s'.", format)
}

func compactTime(d time.Duration) string {
	ms := int64(math.Round(float64(d) / float64(time.Millisecond)))
	neg := ms < 0
	if neg {
		ms = -ms
	}
	parts := []struct {
		n    int64
		unit string
	}{{ms / 86400000, "d"}, {ms / 3600000 % 24, "h"}, {ms / 60000 % 60, "min"}, {ms / 1000 % 60, "s"}, {ms % 1000, "ms"}}
	var out []string
	for _, p := range parts {
		if p.n > 0 {
			out = append(out, fmt.Sprintf("%d%s", p.n, p.unit))
		}
	}
	if len(out) == 0 {
		return "0s"
	}
	s := strings.Join(out, " ")
	if neg {
		return "- " + s
	}
	return s
}

func dateTimeKeywords() []*running.LibKeyword {
	ex := func(a *running.Bound) bool { return running.IsTruthy(a.Get("exclude_millis")) }
	return []*running.LibKeyword{
		k("Get Current Date", "time_zone=local, increment=0, result_format=timestamp, exclude_millis=False", "Returns current local or UTC time with an optional increment.", func(r *running.Runner, a *running.Bound) (any, error) {
			t := time.Now()
			if strings.EqualFold(a.Str("time_zone"), "UTC") {
				t = t.UTC()
			}
			inc, err := parseTimeValue(a.Get("increment"))
			if err != nil {
				return nil, err
			}
			return formatDate(t.Add(inc), a.Str("result_format"), ex(a))
		}),
		k("Convert Date", "date, result_format=timestamp, exclude_millis=False, date_format=None", "Converts between supported date formats.", func(r *running.Runner, a *running.Bound) (any, error) {
			t, err := parseDate(a.Get("date"), optStr(a.Get("date_format")))
			if err != nil {
				return nil, err
			}
			return formatDate(t, a.Str("result_format"), ex(a))
		}),
		k("Convert Time", "time, result_format=number, exclude_millis=False", "Converts between supported time formats.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := parseTimeValue(a.Get("time"))
			if err != nil {
				return nil, err
			}
			return formatTimeValue(d, a.Str("result_format"), ex(a))
		}),
		k("Add Time To Date", "date, time, result_format=timestamp, exclude_millis=False, date_format=None", "Adds time to date and returns the resulting date.", func(r *running.Runner, a *running.Bound) (any, error) {
			t, err := parseDate(a.Get("date"), optStr(a.Get("date_format")))
			if err != nil {
				return nil, err
			}
			d, err := parseTimeValue(a.Get("time"))
			if err != nil {
				return nil, err
			}
			return formatDate(t.Add(d), a.Str("result_format"), ex(a))
		}),
		k("Subtract Time From Date", "date, time, result_format=timestamp, exclude_millis=False, date_format=None", "Subtracts time from date and returns the resulting date.", func(r *running.Runner, a *running.Bound) (any, error) {
			t, err := parseDate(a.Get("date"), optStr(a.Get("date_format")))
			if err != nil {
				return nil, err
			}
			d, err := parseTimeValue(a.Get("time"))
			if err != nil {
				return nil, err
			}
			return formatDate(t.Add(-d), a.Str("result_format"), ex(a))
		}),
		k("Subtract Date From Date", "date1, date2, result_format=number, exclude_millis=False, date1_format=None, date2_format=None", "Subtracts date from another date and returns time between.", func(r *running.Runner, a *running.Bound) (any, error) {
			t1, err := parseDate(a.Get("date1"), optStr(a.Get("date1_format")))
			if err != nil {
				return nil, err
			}
			t2, err := parseDate(a.Get("date2"), optStr(a.Get("date2_format")))
			if err != nil {
				return nil, err
			}
			return formatTimeValue(t1.Sub(t2), a.Str("result_format"), ex(a))
		}),
		k("Add Time To Time", "time1, time2, result_format=number, exclude_millis=False", "Adds time to another time and returns the resulting time.", func(r *running.Runner, a *running.Bound) (any, error) {
			d1, err := parseTimeValue(a.Get("time1"))
			if err != nil {
				return nil, err
			}
			d2, err := parseTimeValue(a.Get("time2"))
			if err != nil {
				return nil, err
			}
			return formatTimeValue(d1+d2, a.Str("result_format"), ex(a))
		}),
		k("Subtract Time From Time", "time1, time2, result_format=number, exclude_millis=False", "Subtracts time from another time and returns the resulting time.", func(r *running.Runner, a *running.Bound) (any, error) {
			d1, err := parseTimeValue(a.Get("time1"))
			if err != nil {
				return nil, err
			}
			d2, err := parseTimeValue(a.Get("time2"))
			if err != nil {
				return nil, err
			}
			return formatTimeValue(d1-d2, a.Str("result_format"), ex(a))
		}),
	}
}
