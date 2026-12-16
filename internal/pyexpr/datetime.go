package pyexpr

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// This file implements the parts of Python's datetime module that Robot
// Framework data commonly uses: naive datetime, date and timedelta objects.

// Timedelta is datetime.timedelta with microsecond resolution.
type Timedelta struct{ Micros int64 }

// Datetime is a naive datetime.datetime.
type Datetime struct{ T time.Time }

// Date is datetime.date.
type Date struct{ T time.Time }

// NewTimedelta returns a timedelta of the given duration.
func NewTimedelta(d time.Duration) *Timedelta { return &Timedelta{Micros: d.Microseconds()} }

// Duration returns the timedelta as a time.Duration.
func (t *Timedelta) Duration() time.Duration { return time.Duration(t.Micros) * time.Microsecond }

func (t *Timedelta) parts() (days, secs, micros int64) {
	days = floorDiv(t.Micros, 86400e6)
	rest := t.Micros - days*86400e6
	return days, rest / 1e6, rest % 1e6
}

// TypeName implements Object.
func (t *Timedelta) TypeName() string { return "timedelta" }

// Call implements Object.
func (t *Timedelta) Call([]any, map[string]any) (any, error) {
	return nil, errorf("TypeError", "'datetime.timedelta' object is not callable")
}

// GetAttr implements Object.
func (t *Timedelta) GetAttr(name string) (any, error) {
	days, secs, micros := t.parts()
	switch name {
	case "days":
		return days, nil
	case "seconds":
		return secs, nil
	case "microseconds":
		return micros, nil
	case "total_seconds":
		return Callable(func([]any, map[string]any) (any, error) { return float64(t.Micros) / 1e6, nil }), nil
	}
	return nil, errorf("AttributeError", "'datetime.timedelta' object has no attribute '%s'", name)
}

// PyRepr is repr(timedelta).
func (t *Timedelta) PyRepr() string {
	days, secs, micros := t.parts()
	var parts []string
	if days != 0 {
		parts = append(parts, fmt.Sprintf("days=%d", days))
	}
	if secs != 0 {
		parts = append(parts, fmt.Sprintf("seconds=%d", secs))
	}
	if micros != 0 {
		parts = append(parts, fmt.Sprintf("microseconds=%d", micros))
	}
	if len(parts) == 0 {
		return "datetime.timedelta(0)"
	}
	return "datetime.timedelta(" + strings.Join(parts, ", ") + ")"
}

// String is str(timedelta).
func (t *Timedelta) String() string {
	days, secs, micros := t.parts()
	s := fmt.Sprintf("%d:%02d:%02d", secs/3600, secs/60%60, secs%60)
	if micros != 0 {
		s += fmt.Sprintf(".%06d", micros)
	}
	if days != 0 {
		plural := "s"
		if days == 1 || days == -1 {
			plural = ""
		}
		s = fmt.Sprintf("%d day%s, %s", days, plural, s)
	}
	return s
}

// TypeName implements Object.
func (d *Datetime) TypeName() string { return "datetime" }

// Call implements Object.
func (d *Datetime) Call([]any, map[string]any) (any, error) {
	return nil, errorf("TypeError", "'datetime.datetime' object is not callable")
}

// GetAttr implements Object.
func (d *Datetime) GetAttr(name string) (any, error) {
	t := d.T
	switch name {
	case "year":
		return int64(t.Year()), nil
	case "month":
		return int64(t.Month()), nil
	case "day":
		return int64(t.Day()), nil
	case "hour":
		return int64(t.Hour()), nil
	case "minute":
		return int64(t.Minute()), nil
	case "second":
		return int64(t.Second()), nil
	case "microsecond":
		return int64(t.Nanosecond() / 1000), nil
	case "date":
		return method0(func() any { return &Date{T: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)} }), nil
	case "timestamp":
		return method0(func() any {
			local := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.Local)
			return float64(local.UnixMicro()) / 1e6
		}), nil
	case "weekday":
		return method0(func() any { return int64((t.Weekday() + 6) % 7) }), nil
	case "isoweekday":
		return method0(func() any { return int64((t.Weekday()+6)%7 + 1) }), nil
	case "isoformat":
		return Callable(func(args []any, kwargs map[string]any) (any, error) {
			sep := "T"
			if len(args) > 0 {
				sep = Str(args[0])
			} else if s, ok := kwargs["sep"]; ok {
				sep = Str(s)
			}
			return d.isoformat(sep), nil
		}), nil
	case "strftime":
		return Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("strftime", args, 1, 1); err != nil {
				return nil, err
			}
			return Strftime(t, Str(args[0])), nil
		}), nil
	case "replace":
		return Callable(func(args []any, kwargs map[string]any) (any, error) {
			f := map[string]int{"year": t.Year(), "month": int(t.Month()), "day": t.Day(), "hour": t.Hour(),
				"minute": t.Minute(), "second": t.Second(), "microsecond": t.Nanosecond() / 1000}
			for k, v := range kwargs {
				n, ok := asInt(v)
				if _, known := f[k]; !ok || !known {
					return nil, errorf("TypeError", "'%s' is an invalid keyword argument for replace()", k)
				}
				f[k] = int(n)
			}
			return newDatetime(f["year"], f["month"], f["day"], f["hour"], f["minute"], f["second"], f["microsecond"])
		}), nil
	}
	return nil, errorf("AttributeError", "'datetime.datetime' object has no attribute '%s'", name)
}

func method0(f func() any) Callable {
	return func(args []any, _ map[string]any) (any, error) {
		if len(args) > 0 {
			return nil, errorf("TypeError", "takes no arguments (%d given)", len(args))
		}
		return f(), nil
	}
}

func (d *Datetime) isoformat(sep string) string {
	s := d.T.Format("2006-01-02") + sep + d.T.Format("15:04:05")
	if us := d.T.Nanosecond() / 1000; us != 0 {
		s += fmt.Sprintf(".%06d", us)
	}
	return s
}

// String is str(datetime).
func (d *Datetime) String() string { return d.isoformat(" ") }

// PyRepr is repr(datetime).
func (d *Datetime) PyRepr() string {
	t := d.T
	fields := []int{t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond() / 1000}
	n := 7
	for n > 5 && fields[n-1] == 0 {
		n--
	}
	parts := make([]string, n)
	for i := 0; i < n; i++ {
		parts[i] = fmt.Sprint(fields[i])
	}
	return "datetime.datetime(" + strings.Join(parts, ", ") + ")"
}

// TypeName implements Object.
func (d *Date) TypeName() string { return "date" }

// Call implements Object.
func (d *Date) Call([]any, map[string]any) (any, error) {
	return nil, errorf("TypeError", "'datetime.date' object is not callable")
}

// GetAttr implements Object.
func (d *Date) GetAttr(name string) (any, error) {
	t := d.T
	switch name {
	case "year":
		return int64(t.Year()), nil
	case "month":
		return int64(t.Month()), nil
	case "day":
		return int64(t.Day()), nil
	case "weekday":
		return method0(func() any { return int64((t.Weekday() + 6) % 7) }), nil
	case "isoweekday":
		return method0(func() any { return int64((t.Weekday()+6)%7 + 1) }), nil
	case "isoformat":
		return method0(func() any { return d.String() }), nil
	case "strftime":
		return Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("strftime", args, 1, 1); err != nil {
				return nil, err
			}
			return Strftime(t, Str(args[0])), nil
		}), nil
	}
	return nil, errorf("AttributeError", "'datetime.date' object has no attribute '%s'", name)
}

// String is str(date).
func (d *Date) String() string { return d.T.Format("2006-01-02") }

// PyRepr is repr(date).
func (d *Date) PyRepr() string {
	return fmt.Sprintf("datetime.date(%d, %d, %d)", d.T.Year(), int(d.T.Month()), d.T.Day())
}

func newDatetime(y, mo, d, h, mi, s, us int) (*Datetime, error) {
	if mo < 1 || mo > 12 {
		return nil, errorf("ValueError", "month must be in 1..12")
	}
	t := time.Date(y, time.Month(mo), d, h, mi, s, us*1000, time.UTC)
	if t.Day() != d {
		return nil, errorf("ValueError", "day is out of range for month")
	}
	if h < 0 || h > 23 || mi < 0 || mi > 59 || s < 0 || s > 59 || us < 0 || us > 999999 {
		return nil, errorf("ValueError", "time component out of range")
	}
	return &Datetime{T: t}, nil
}

// NewDatetime returns a naive datetime for the wall clock of t.
func NewDatetime(t time.Time) *Datetime {
	return &Datetime{T: time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/1000*1000, time.UTC)}
}

// NewDate returns the date of t.
func NewDate(t time.Time) *Date {
	return &Date{T: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

// datetimeBinary implements arithmetic on datetime objects.
func datetimeBinary(op string, l, r any) (any, bool, error) {
	switch x := l.(type) {
	case *Timedelta:
		switch y := r.(type) {
		case *Timedelta:
			switch op {
			case "+":
				return &Timedelta{x.Micros + y.Micros}, true, nil
			case "-":
				return &Timedelta{x.Micros - y.Micros}, true, nil
			case "/":
				if y.Micros == 0 {
					return nil, true, errorf("ZeroDivisionError", "division by zero")
				}
				return float64(x.Micros) / float64(y.Micros), true, nil
			case "//":
				if y.Micros == 0 {
					return nil, true, errorf("ZeroDivisionError", "integer division or modulo by zero")
				}
				return floorDiv(x.Micros, y.Micros), true, nil
			case "%":
				if y.Micros == 0 {
					return nil, true, errorf("ZeroDivisionError", "integer division or modulo by zero")
				}
				return &Timedelta{x.Micros - floorDiv(x.Micros, y.Micros)*y.Micros}, true, nil
			}
		case *Datetime:
			if op == "+" {
				return &Datetime{T: y.T.Add(x.Duration())}, true, nil
			}
		case *Date:
			if op == "+" {
				return &Date{T: y.T.AddDate(0, 0, int(x.Micros/86400e6))}, true, nil
			}
		default:
			if f, isInt, ok := numeric(r); ok {
				switch op {
				case "*":
					return &Timedelta{roundHalfEven(float64(x.Micros) * f)}, true, nil
				case "/", "//":
					if f == 0 {
						return nil, true, errorf("ZeroDivisionError", "division by zero")
					}
					if op == "//" && isInt {
						return &Timedelta{floorDiv(x.Micros, int64(f))}, true, nil
					}
					return &Timedelta{roundHalfEven(float64(x.Micros) / f)}, true, nil
				}
			}
		}
	case *Datetime:
		switch y := r.(type) {
		case *Timedelta:
			switch op {
			case "+":
				return &Datetime{T: x.T.Add(y.Duration())}, true, nil
			case "-":
				return &Datetime{T: x.T.Add(-y.Duration())}, true, nil
			}
		case *Datetime:
			if op == "-" {
				return &Timedelta{x.T.Sub(y.T).Microseconds()}, true, nil
			}
		}
	case *Date:
		switch y := r.(type) {
		case *Timedelta:
			days := int(floorDiv(y.Micros, 86400e6))
			switch op {
			case "+":
				return &Date{T: x.T.AddDate(0, 0, days)}, true, nil
			case "-":
				return &Date{T: x.T.AddDate(0, 0, -days)}, true, nil
			}
		case *Date:
			if op == "-" {
				return &Timedelta{x.T.Sub(y.T).Microseconds()}, true, nil
			}
		}
	default:
		if y, ok := r.(*Timedelta); ok && op == "*" {
			if f, _, ok := numeric(l); ok {
				return &Timedelta{roundHalfEven(float64(y.Micros) * f)}, true, nil
			}
		}
	}
	return nil, false, nil
}

func roundHalfEven(f float64) int64 { return int64(math.RoundToEven(f)) }

// datetimeCompare orders values of the same datetime type.
func datetimeCompare(a, b any) (int, bool) {
	switch x := a.(type) {
	case *Timedelta:
		if y, ok := b.(*Timedelta); ok {
			return cmp3(x.Micros < y.Micros, x.Micros > y.Micros), true
		}
	case *Datetime:
		if y, ok := b.(*Datetime); ok {
			return x.T.Compare(y.T), true
		}
	case *Date:
		if y, ok := b.(*Date); ok {
			return x.T.Compare(y.T), true
		}
	}
	return 0, false
}

func datetimeModule() *Module {
	timedelta := &classType{name: "timedelta", new: func(args []any, kwargs map[string]any) (any, error) {
		names := []string{"days", "seconds", "microseconds", "milliseconds", "minutes", "hours", "weeks"}
		units := map[string]float64{"days": 86400e6, "seconds": 1e6, "microseconds": 1, "milliseconds": 1e3,
			"minutes": 60e6, "hours": 3600e6, "weeks": 7 * 86400e6}
		if len(args) > len(names) {
			return nil, errorf("TypeError", "timedelta() takes at most 7 arguments (%d given)", len(args))
		}
		values := map[string]any{}
		for i, a := range args {
			values[names[i]] = a
		}
		for k, v := range kwargs {
			if _, ok := units[k]; !ok {
				return nil, errorf("TypeError", "'%s' is an invalid keyword argument for __new__()", k)
			}
			values[k] = v
		}
		total := 0.0
		for k, v := range values {
			f, _, ok := numeric(v)
			if !ok {
				return nil, errorf("TypeError", "unsupported type for timedelta %s component: %s", k, TypeName(v))
			}
			total += f * units[k]
		}
		return &Timedelta{roundHalfEven(total)}, nil
	}}
	intArgs := func(name string, args []any, kwargs map[string]any, names []string, required int) ([]int, error) {
		out := make([]int, len(names))
		if len(args) > len(names) {
			return nil, errorf("TypeError", "%s() takes at most %d arguments (%d given)", name, len(names), len(args))
		}
		set := make([]bool, len(names))
		for i, a := range args {
			n, ok := asInt(a)
			if _, isFloat := a.(float64); !ok || isFloat {
				return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(a))
			}
			out[i], set[i] = int(n), true
		}
		for k, v := range kwargs {
			found := false
			for i, n := range names {
				if n == k {
					iv, ok := asInt(v)
					if !ok {
						return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(v))
					}
					out[i], set[i], found = int(iv), true, true
				}
			}
			if !found {
				return nil, errorf("TypeError", "'%s' is an invalid keyword argument for %s()", k, name)
			}
		}
		for i := 0; i < required; i++ {
			if !set[i] {
				return nil, errorf("TypeError", "function missing required argument '%s' (pos %d)", names[i], i+1)
			}
		}
		return out, nil
	}
	dt := &classType{name: "datetime", new: func(args []any, kwargs map[string]any) (any, error) {
		f, err := intArgs("datetime", args, kwargs, []string{"year", "month", "day", "hour", "minute", "second", "microsecond"}, 3)
		if err != nil {
			return nil, err
		}
		return newDatetime(f[0], f[1], f[2], f[3], f[4], f[5], f[6])
	}}
	dt.attrs = map[string]any{
		"strptime": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("strptime", args, 2, 2); err != nil {
				return nil, err
			}
			s, ok1 := args[0].(string)
			f, ok2 := args[1].(string)
			if !ok1 || !ok2 {
				return nil, errorf("TypeError", "strptime() argument 1 must be str, not %s", TypeName(args[0]))
			}
			return Strptime(s, f)
		}),
		"now":   method0(func() any { return NewDatetime(time.Now()) }),
		"today": method0(func() any { return NewDatetime(time.Now()) }),
		"fromtimestamp": fn1("fromtimestamp", func(v any) (any, error) {
			f, _, ok := numeric(v)
			if !ok {
				return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(v))
			}
			sec, frac := math.Modf(f)
			return NewDatetime(time.Unix(int64(sec), int64(math.Round(frac*1e6))*1000)), nil
		}),
	}
	date := &classType{name: "date", new: func(args []any, kwargs map[string]any) (any, error) {
		f, err := intArgs("date", args, kwargs, []string{"year", "month", "day"}, 3)
		if err != nil {
			return nil, err
		}
		d, err := newDatetime(f[0], f[1], f[2], 0, 0, 0, 0)
		if err != nil {
			return nil, err
		}
		return &Date{T: d.T}, nil
	}}
	date.attrs = map[string]any{"today": method0(func() any { return NewDate(time.Now()) })}
	return &Module{Name: "datetime", Attrs: map[string]any{"datetime": dt, "date": date, "timedelta": timedelta}}
}

// Strftime formats t like time.strftime for the common directives.
func Strftime(t time.Time, format string) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' || i+1 >= len(format) {
			b.WriteByte(c)
			continue
		}
		i++
		switch format[i] {
		case 'Y':
			fmt.Fprintf(&b, "%04d", t.Year())
		case 'y':
			fmt.Fprintf(&b, "%02d", t.Year()%100)
		case 'm':
			fmt.Fprintf(&b, "%02d", int(t.Month()))
		case 'd':
			fmt.Fprintf(&b, "%02d", t.Day())
		case 'H':
			fmt.Fprintf(&b, "%02d", t.Hour())
		case 'I':
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			fmt.Fprintf(&b, "%02d", h)
		case 'M':
			fmt.Fprintf(&b, "%02d", t.Minute())
		case 'S':
			fmt.Fprintf(&b, "%02d", t.Second())
		case 'f':
			fmt.Fprintf(&b, "%06d", t.Nanosecond()/1000)
		case 'p':
			if t.Hour() < 12 {
				b.WriteString("AM")
			} else {
				b.WriteString("PM")
			}
		case 'b':
			b.WriteString(t.Month().String()[:3])
		case 'B':
			b.WriteString(t.Month().String())
		case 'a':
			b.WriteString(t.Weekday().String()[:3])
		case 'A':
			b.WriteString(t.Weekday().String())
		case 'j':
			fmt.Fprintf(&b, "%03d", t.YearDay())
		case 'w':
			fmt.Fprintf(&b, "%d", int(t.Weekday()))
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(format[i])
		}
	}
	return b.String()
}

// classType is a class object of the datetime module.
type classType struct {
	name  string
	new   Callable
	attrs map[string]any
}

func (c *classType) TypeName() string { return "type" }

func (c *classType) Call(args []any, kwargs map[string]any) (any, error) { return c.new(args, kwargs) }

func (c *classType) GetAttr(name string) (any, error) {
	if a, ok := c.attrs[name]; ok {
		return a, nil
	}
	return nil, errorf("AttributeError", "type object 'datetime.%s' has no attribute '%s'", c.name, name)
}

func (c *classType) PyRepr() string { return "<class 'datetime." + c.name + "'>" }

func (c *classType) String() string { return c.PyRepr() }

var strptimePatterns = map[byte]string{
	'd': `(?P<d>3[01]|[12]\d|0[1-9]|[1-9]| [1-9])`,
	'f': `(?P<f>[0-9]{1,6})`,
	'H': `(?P<H>2[0-3]|[0-1]\d|\d)`,
	'I': `(?P<I>1[0-2]|0[1-9]|[1-9]| [1-9])`,
	'j': `(?P<j>36[0-6]|3[0-5]\d|[12]\d\d|0[1-9]\d|00[1-9]|[1-9]\d|0[1-9]|[1-9])`,
	'm': `(?P<m>1[0-2]|0[1-9]|[1-9])`,
	'M': `(?P<M>[0-5]\d|\d)`,
	'S': `(?P<S>6[0-1]|[0-5]\d|\d)`,
	'y': `(?P<y>\d\d)`,
	'Y': `(?P<Y>\d\d\d\d)`,
	'p': `(?P<p>am|pm)`,
	'b': `(?P<b>january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)`,
	'a': `(?P<a>monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tue|wed|thu|fri|sat|sun)`,
}

// Strptime is datetime.datetime.strptime for the common directives.
func Strptime(value, format string) (*Datetime, error) {
	var re strings.Builder
	seen := map[byte]bool{}
	for i := 0; i < len(format); i++ {
		c := format[i]
		switch {
		case c == '%' && i+1 < len(format):
			i++
			d := format[i]
			switch d {
			case 'B':
				d = 'b'
			case 'A':
				d = 'a'
			}
			if d == '%' {
				re.WriteString("%")
				continue
			}
			p, ok := strptimePatterns[d]
			if !ok {
				return nil, errorf("ValueError", "'%c' is a bad directive in format '%s'", format[i], format)
			}
			if seen[d] {
				// Python reports a redefinition error; later uses must match
				// the same value, approximated with a non-capturing copy.
				p = "(?:" + p[strings.Index(p, ">")+1:]
			}
			seen[d] = true
			re.WriteString(p)
		case c == ' ' || c == '\t' || c == '\n':
			for i+1 < len(format) && strings.IndexByte(" \t\n", format[i+1]) >= 0 {
				i++
			}
			re.WriteString(`\s+`)
		default:
			re.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	rx, err := regexp.Compile("(?i)^(?:" + re.String() + ")")
	if err != nil {
		return nil, errorf("ValueError", "invalid format '%s'", format)
	}
	loc := rx.FindStringSubmatchIndex(value)
	if loc == nil {
		return nil, errorf("ValueError", "time data %s does not match format %s", Repr(value), Repr(format))
	}
	if loc[1] != len(value) {
		return nil, errorf("ValueError", "unconverted data remains: %s", value[loc[1]:])
	}
	get := func(name string) (string, bool) {
		i := rx.SubexpIndex(name)
		if i < 0 || loc[2*i] < 0 {
			return "", false
		}
		return value[loc[2*i]:loc[2*i+1]], true
	}
	num := func(name string, def int) int {
		s, ok := get(name)
		if !ok {
			return def
		}
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		return n
	}
	year := num("Y", 1900)
	if y, ok := get("y"); ok {
		n, _ := strconv.Atoi(y)
		if n <= 68 {
			year = 2000 + n
		} else {
			year = 1900 + n
		}
	}
	month := num("m", 1)
	if b, ok := get("b"); ok {
		for i, name := range []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"} {
			if strings.HasPrefix(strings.ToLower(b), name) {
				month = i + 1
			}
		}
	}
	hour := num("H", 0)
	if _, ok := get("I"); ok {
		hour = num("I", 12) % 12
		if p, ok := get("p"); ok && strings.EqualFold(p, "pm") {
			hour += 12
		}
	}
	micro := 0
	if f, ok := get("f"); ok {
		micro, _ = strconv.Atoi(f + strings.Repeat("0", 6-len(f)))
	}
	day := num("d", 1)
	if _, ok := get("j"); ok {
		t := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, num("j", 1)-1)
		month, day = int(t.Month()), t.Day()
	}
	return newDatetime(year, month, day, hour, num("M", 0), num("S", 0), micro)
}
