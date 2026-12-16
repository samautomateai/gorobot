package stdlibs

import (
	"math"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

// This file ports robot.libraries.DateTime: dates are naive datetimes in
// local time and times are float seconds.

func init() {
	running.RegisterLibrary("DateTime", func(r *running.Runner, args []any) (*running.Library, error) {
		return running.NewLibrary("DateTime", true, dateTimeKeywords()), nil
	})
}

// rfDate is DateTime.Date.
type rfDate struct{ t time.Time }

func newRFDate(v any, inputFormat string) (rfDate, error) {
	switch x := v.(type) {
	case *pyexpr.Datetime:
		return rfDate{x.T}, nil
	case *pyexpr.Date:
		return rfDate{x.T}, nil
	case bool:
		return epochToDate(float64(map[bool]int{false: 0, true: 1}[x])), nil
	case int64:
		return epochToDate(float64(x)), nil
	case float64:
		return epochToDate(x), nil
	}
	// Other values are converted to strings by the DateInput union.
	return stringToDate(pyexpr.Str(v), inputFormat)
}

// epochToDate is datetime.fromtimestamp: the local wall clock time.
func epochToDate(secs float64) rfDate {
	sec, frac := math.Modf(secs)
	micros := int64(math.RoundToEven(frac * 1e6))
	return rfDate{pyexpr.NewDatetime(time.Unix(int64(sec), micros*1000)).T}
}

func stringToDate(s, inputFormat string) (rfDate, error) {
	if up := strings.ToUpper(s); up == "TODAY" || up == "NOW" {
		return rfDate{pyexpr.NewDatetime(time.Now()).T}, nil
	}
	if inputFormat == "" {
		var digits strings.Builder
		for _, r := range s {
			if r >= '0' && r <= '9' {
				digits.WriteRune(r)
			}
		}
		n := digits.String()
		if len(n) < 8 || len(n) > 20 {
			return rfDate{}, fail("ValueError: Invalid timestamp '%s'.", s)
		}
		d, t := n[:8], n[8:]+strings.Repeat("0", max(0, 12-len(n[8:])))
		s = d[:4] + "-" + d[4:6] + "-" + d[6:8] + " " + t[:2] + ":" + t[2:4] + ":" + t[4:6] + "." + t[6:]
		inputFormat = "%Y-%m-%d %H:%M:%S.%f"
	}
	dt, err := pyexpr.Strptime(s, inputFormat)
	if err != nil {
		return rfDate{}, fail("%s", err.Error())
	}
	return rfDate{dt.T}, nil
}

// epoch is Date.seconds: the wall clock interpreted as local time.
func (d rfDate) epoch() float64 {
	t := d.t
	local := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.Local)
	return float64(local.UnixMicro()) / 1e6
}

func (d rfDate) convert(format string, millis bool) (any, error) {
	t := d.t
	if !millis {
		up := 0
		if t.Nanosecond()/1000 >= 500000 {
			up = 1
		}
		t = t.Truncate(time.Second).Add(time.Duration(up) * time.Second)
	}
	if strings.Contains(format, "%") {
		return pyexpr.Strftime(t, format), nil
	}
	switch strings.ToLower(format) {
	case "timestamp":
		if !millis {
			return t.Format("2006-01-02 15:04:05"), nil
		}
		ms := int(math.RoundToEven(float64(t.Nanosecond()/1000) / 1000))
		if ms == 1000 {
			t, ms = t.Add(time.Second), 0
		}
		return t.Format("2006-01-02 15:04:05") + "." + pad3(ms), nil
	case "datetime":
		return &pyexpr.Datetime{T: t}, nil
	case "date":
		return pyexpr.NewDate(t), nil
	case "epoch":
		return rfDate{t}.epoch(), nil
	}
	return nil, fail("ValueError: Unknown format '%s'.", format)
}

func pad3(n int) string {
	s := "00" + itoa(n)
	return s[len(s)-3:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// literalArg is the Literal argument conversion: values match the options
// case-insensitively and are normalized to them.
func literalArg(name string, v any, options ...string) (string, error) {
	s := pyexpr.Str(v)
	for _, o := range options {
		if strings.EqualFold(o, s) {
			return o, nil
		}
	}
	quoted := make([]string, len(options))
	for i, o := range options {
		quoted[i] = "'" + o + "'"
	}
	expected := strings.Join(quoted[:len(quoted)-1], ", ") + " or " + quoted[len(quoted)-1]
	return "", fail("ValueError: Argument '%s' got value '%s' that cannot be converted to %s.", name, s, expected)
}

func timeFormat(a *running.Bound) (string, error) {
	return literalArg("result_format", a.Get("result_format"), "number", "verbose", "compact", "timer", "timedelta")
}

func timeSecs(v any) (float64, error) {
	secs, err := running.TimestrToSecs(v)
	if err != nil {
		return 0, err
	}
	return secs, nil
}

func secsDuration(secs float64) time.Duration {
	return time.Duration(math.RoundToEven(secs*1e6)) * time.Microsecond
}

// convertTime is DateTime.Time.convert.
func convertTime(secs float64, format string, millis bool) (any, error) {
	if !millis {
		secs = math.RoundToEven(secs)
	}
	switch strings.ToLower(format) {
	case "number":
		return secs, nil
	case "verbose":
		return running.SecsToTimestrFloat(secs, false)
	case "compact":
		return running.SecsToTimestrFloat(secs, true)
	case "timer":
		return running.ElapsedTimeToString(secs, millis)
	case "timedelta":
		if math.IsNaN(secs) || math.Abs(secs) > 999999999*86400 {
			s, _ := running.SecsToTimestrFloat(secs, false)
			return nil, fail("ValueError: %s cannot be represented as a timedelta object. Values must be between -999999999 and 999999999 days.", s)
		}
		return &pyexpr.Timedelta{Micros: int64(math.RoundToEven(secs * 1e6))}, nil
	}
	return nil, fail("ValueError: Unknown format '%s'.", format)
}

func dateTimeKeywords() []*running.LibKeyword {
	millis := func(a *running.Bound) bool { return !running.IsTruthy(a.Get("exclude_millis")) }
	date := func(a *running.Bound, arg, format string) (rfDate, error) {
		return newRFDate(a.Get(arg), optStr(a.Get(format)))
	}
	return []*running.LibKeyword{
		k("Get Current Date", "time_zone=local, increment=0, result_format=timestamp, exclude_millis=False", "Returns current local or UTC time with an optional increment.", func(r *running.Runner, a *running.Bound) (any, error) {
			tz, err := literalArg("time_zone", a.Get("time_zone"), "local", "UTC")
			if err != nil {
				return nil, err
			}
			zone, format := strings.ToUpper(tz), a.Str("result_format")
			now := time.Now()
			switch {
			case zone == "LOCAL" || strings.ToUpper(format) == "EPOCH":
			case zone == "UTC":
				now = now.UTC()
			default:
				return nil, fail("ValueError: Unsupported timezone '%s'.", a.Str("time_zone"))
			}
			inc, err := timeSecs(a.Get("increment"))
			if err != nil {
				return nil, err
			}
			d := rfDate{pyexpr.NewDatetime(now).T.Add(secsDuration(inc))}
			return d.convert(format, millis(a))
		}),
		k("Convert Date", "date, result_format=timestamp, exclude_millis=False, date_format=None", "Converts between supported date formats.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := date(a, "date", "date_format")
			if err != nil {
				return nil, err
			}
			return d.convert(a.Str("result_format"), millis(a))
		}),
		k("Convert Time", "time, result_format=number, exclude_millis=False", "Converts between supported time formats.", func(r *running.Runner, a *running.Bound) (any, error) {
			secs, err := timeSecs(a.Get("time"))
			if err != nil {
				return nil, err
			}
			format, err := timeFormat(a)
			if err != nil {
				return nil, err
			}
			return convertTime(secs, format, millis(a))
		}),
		k("Subtract Date From Date", "date1, date2, result_format=number, exclude_millis=False, date1_format=None, date2_format=None", "Subtracts date from another date and returns time between.", func(r *running.Runner, a *running.Bound) (any, error) {
			d1, err := date(a, "date1", "date1_format")
			if err != nil {
				return nil, err
			}
			d2, err := date(a, "date2", "date2_format")
			if err != nil {
				return nil, err
			}
			secs := float64(d1.t.Sub(d2.t).Microseconds()) / 1e6
			format, err := timeFormat(a)
			if err != nil {
				return nil, err
			}
			return convertTime(secs, format, millis(a))
		}),
		k("Add Time To Date", "date, time, result_format=timestamp, exclude_millis=False, date_format=None", "Adds time to date and returns the resulting date.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := date(a, "date", "date_format")
			if err != nil {
				return nil, err
			}
			secs, err := timeSecs(a.Get("time"))
			if err != nil {
				return nil, err
			}
			return rfDate{d.t.Add(secsDuration(secs))}.convert(a.Str("result_format"), millis(a))
		}),
		k("Subtract Time From Date", "date, time, result_format=timestamp, exclude_millis=False, date_format=None", "Subtracts time from date and returns the resulting date.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := date(a, "date", "date_format")
			if err != nil {
				return nil, err
			}
			secs, err := timeSecs(a.Get("time"))
			if err != nil {
				return nil, err
			}
			return rfDate{d.t.Add(-secsDuration(secs))}.convert(a.Str("result_format"), millis(a))
		}),
		k("Add Time To Time", "time1, time2, result_format=number, exclude_millis=False", "Adds time to another time and returns the resulting time.", func(r *running.Runner, a *running.Bound) (any, error) {
			t1, err := timeSecs(a.Get("time1"))
			if err != nil {
				return nil, err
			}
			t2, err := timeSecs(a.Get("time2"))
			if err != nil {
				return nil, err
			}
			format, err := timeFormat(a)
			if err != nil {
				return nil, err
			}
			return convertTime(t1+t2, format, millis(a))
		}),
		k("Subtract Time From Time", "time1, time2, result_format=number, exclude_millis=False", "Subtracts time from another time and returns the resulting time.", func(r *running.Runner, a *running.Bound) (any, error) {
			t1, err := timeSecs(a.Get("time1"))
			if err != nil {
				return nil, err
			}
			t2, err := timeSecs(a.Get("time2"))
			if err != nil {
				return nil, err
			}
			format, err := timeFormat(a)
			if err != nil {
				return nil, err
			}
			return convertTime(t1-t2, format, millis(a))
		}),
	}
}
