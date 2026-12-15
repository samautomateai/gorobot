package running

import (
	"math"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func TestTimestrToSecs(t *testing.T) {
	cases := map[any]float64{
		"1": 1, " 1.5 ": 1.5, "1_000": 1000, "01:02": 62, "-1:00:00.5": -3600.5, "+00:01:02.25": 62.25,
		"1 day 2 hours 3 min 4 s 5 ms 6 us 7 ns 1 week": 7*86400 + 86400 + 7200 + 180 + 4 + 0.005 + 0.000006 + 0.000000007,
		"- 2 minutes": -120, "0.123 ms": 0.000123, int64(3): 3, 2.5: 2.5, true: 1, false: 0,
		&pyexpr.Timedelta{Micros: 1500000}: 1.5, "1e3": 1000,
	}
	for in, want := range cases {
		got, err := TimestrToSecs(in)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Errorf("TimestrToSecs(%v) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []any{"", "x", "1 s 2 s", "1x", "_1", "1__0", "0x10", nil, "1 hour x"} {
		if _, err := TimestrToSecs(bad); err == nil {
			t.Errorf("TimestrToSecs(%v) should fail", bad)
		}
	}
	if v, ok := pyFloat("1e999"); !ok || !math.IsInf(v, 1) {
		t.Errorf("overflow float %v %v", v, ok)
	}
}

func TestSecsToTimestrFloat(t *testing.T) {
	cases := []struct {
		secs    float64
		compact bool
		want    string
	}{
		{0, false, "0 seconds"}, {0, true, "0s"}, {1, false, "1 second"}, {90061.5, false, "1 day 1 hour 1 minute 1 second 500 milliseconds"},
		{-90061.5, true, "- 1d 1h 1min 1s 500ms"}, {0.9996, true, "1s"}, {7200, false, "2 hours"},
	}
	for _, c := range cases {
		if got, err := SecsToTimestrFloat(c.secs, c.compact); err != nil || got != c.want {
			t.Errorf("SecsToTimestrFloat(%v, %v) = %q, %v; want %q", c.secs, c.compact, got, err, c.want)
		}
	}
	if _, err := SecsToTimestrFloat(math.Inf(1), false); err == nil {
		t.Error("inf accepted")
	}
	elapsed := []struct {
		secs   float64
		millis bool
		want   string
	}{{3723.5, true, "01:02:03.500"}, {3723.5, false, "01:02:04"}, {-61, true, "-00:01:01.000"}, {0.0004, true, "00:00:00.000"}}
	for _, c := range elapsed {
		if got, err := ElapsedTimeToString(c.secs, c.millis); err != nil || got != c.want {
			t.Errorf("ElapsedTimeToString(%v, %v) = %q; want %q", c.secs, c.millis, got, c.want)
		}
	}
	if _, err := ElapsedTimeToString(math.NaN(), true); err == nil {
		t.Error("nan accepted")
	}
}

func TestConvertDateValue(t *testing.T) {
	for in, want := range map[any]string{
		"2014-06-11 10:07:42.5": "datetime.datetime(2014, 6, 11, 10, 7, 42, 500000)",
		"20140611":              "datetime.datetime(2014, 6, 11, 0, 0)",
		mustDate(t):             "datetime.datetime(2014, 6, 11, 0, 0)",
	} {
		dt, err := convertDateValue(in)
		if err != nil || pyexpr.Repr(dt) != want {
			t.Errorf("convertDateValue(%v) = %v, %v", in, dt, err)
		}
	}
	for _, in := range []any{int64(0), 1.5} {
		if _, err := convertDateValue(in); err != nil {
			t.Errorf("epoch %v: %v", in, err)
		}
	}
	for _, bad := range []any{"x", "2014-13-01"} {
		if _, err := convertDateValue(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	for _, typ := range []string{"datetime", "date"} {
		info, _ := ParseType(typ)
		for _, v := range []any{"now", "TODAY"} {
			if _, err := info.Convert(v, nil, "Argument"); err != nil {
				t.Errorf("%s %v: %v", typ, v, err)
			}
		}
	}
	info, _ := ParseType("date")
	if _, err := info.Convert("2014-06-11 10:00", nil, "Argument"); err == nil {
		t.Error("datetime accepted as date")
	}
}

func mustDate(t *testing.T) *pyexpr.Date {
	t.Helper()
	dt, err := pyexpr.Strptime("2014-06-11", "%Y-%m-%d")
	if err != nil {
		t.Fatal(err)
	}
	return pyexpr.NewDate(dt.T)
}
