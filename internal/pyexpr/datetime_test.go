package pyexpr

import (
	"testing"
	"time"
)

func TestDatetimeModule(t *testing.T) {
	cases := map[string]string{
		"datetime.datetime(2014, 6, 11, 10, 7, 42, 123000)":                                                           "datetime.datetime(2014, 6, 11, 10, 7, 42, 123000)",
		"datetime.datetime(2014, 6, 11)":                                                                              "datetime.datetime(2014, 6, 11, 0, 0)",
		"str(datetime.datetime(2014, 6, 11, 10, 7))":                                                                  "'2014-06-11 10:07:00'",
		"str(datetime.datetime(2014, 6, 11, 10, 7, 1, 5))":                                                            "'2014-06-11 10:07:01.000005'",
		"datetime.timedelta(days=1, seconds=3.5)":                                                                     "datetime.timedelta(days=1, seconds=3, microseconds=500000)",
		"datetime.timedelta()":                                                                                        "datetime.timedelta(0)",
		"str(datetime.timedelta(hours=-1))":                                                                           "'-1 day, 23:00:00'",
		"str(datetime.timedelta(days=2, microseconds=1))":                                                             "'2 days, 0:00:00.000001'",
		"datetime.datetime(2020, 1, 2) - datetime.datetime(2020, 1, 1)":                                               "datetime.timedelta(days=1)",
		"(datetime.date(2020, 3, 1) - datetime.timedelta(days=1)).isoformat()":                                        "'2020-02-29'",
		"datetime.timedelta(minutes=1).total_seconds()":                                                               "60.0",
		"datetime.timedelta(1) > datetime.timedelta(0)":                                                               "True",
		"datetime.datetime(2020, 1, 1).strftime('%Y/%m/%d %H:%M %A %b %j %p %I %y %f %%')":                            "'2020/01/01 00:00 Wednesday Jan 001 AM 12 20 000000 %'",
		"datetime.datetime(2020, 1, 1) + datetime.timedelta(hours=25)":                                                "datetime.datetime(2020, 1, 2, 1, 0)",
		"datetime.timedelta(hours=1) + datetime.datetime(2020, 1, 1)":                                                 "datetime.datetime(2020, 1, 1, 1, 0)",
		"datetime.datetime(2020, 1, 1, 1) - datetime.timedelta(hours=1)":                                              "datetime.datetime(2020, 1, 1, 0, 0)",
		"datetime.timedelta(seconds=10) * 2, 2 * datetime.timedelta(seconds=1)":                                       "(datetime.timedelta(seconds=20), datetime.timedelta(seconds=2))",
		"datetime.timedelta(seconds=10) / 4, datetime.timedelta(seconds=10) // 3":                                     "(datetime.timedelta(seconds=2, microseconds=500000), datetime.timedelta(seconds=3, microseconds=333333))",
		"datetime.timedelta(seconds=10) / datetime.timedelta(seconds=4)":                                              "2.5",
		"datetime.timedelta(seconds=10) // datetime.timedelta(seconds=4)":                                             "2",
		"datetime.timedelta(seconds=10) % datetime.timedelta(seconds=4)":                                              "datetime.timedelta(seconds=2)",
		"-datetime.timedelta(seconds=1), +datetime.timedelta(1)":                                                      "(datetime.timedelta(days=-1, seconds=86399), datetime.timedelta(days=1))",
		"datetime.timedelta(seconds=1) - datetime.timedelta(seconds=3)":                                               "datetime.timedelta(days=-1, seconds=86398)",
		"datetime.date(2020, 1, 1) + datetime.timedelta(days=31)":                                                     "datetime.date(2020, 2, 1)",
		"datetime.date(2020, 1, 3) - datetime.date(2020, 1, 1)":                                                       "datetime.timedelta(days=2)",
		"str(datetime.date(2020, 1, 3)), datetime.date(2020, 1, 3).weekday(), datetime.date(2020, 1, 3).isoweekday()": "('2020-01-03', 4, 5)",
		"datetime.date(2020, 1, 3).strftime('%d.%m.%Y'), datetime.date(2020, 1, 3).year, datetime.date(2020, 1, 3).month, datetime.date(2020, 1, 3).day":             "('03.01.2020', 2020, 1, 3)",
		"[getattr(datetime.datetime(2020, 1, 2, 3, 4, 5, 6), a) for a in ['year', 'month', 'day', 'hour', 'minute', 'second', 'microsecond']]":                       "[2020, 1, 2, 3, 4, 5, 6]",
		"datetime.datetime(2020, 1, 2, 3, 4, 5).isoformat(), datetime.datetime(2020, 1, 2).isoformat(' ')":                                                           "('2020-01-02T03:04:05', '2020-01-02 00:00:00')",
		"datetime.datetime(2020, 1, 2).date(), datetime.datetime(2020, 1, 2).weekday(), datetime.datetime(2020, 1, 2).isoweekday()":                                  "(datetime.date(2020, 1, 2), 3, 4)",
		"datetime.datetime(2020, 1, 2).replace(year=2021, hour=5)":                                                                                                   "datetime.datetime(2021, 1, 2, 5, 0)",
		"datetime.timedelta(days=1, seconds=5, microseconds=7).days, datetime.timedelta(days=1, seconds=5).seconds, datetime.timedelta(microseconds=7).microseconds": "(1, 5, 7)",
		"datetime.datetime(2020, 1, 1) == datetime.datetime(2020, 1, 1), datetime.date(2020, 1, 1) < datetime.date(2020, 1, 2)":                                      "(True, True)",
		"datetime.datetime(year=2020, month=2, day=3)":                                                                                                               "datetime.datetime(2020, 2, 3, 0, 0)",
		"datetime.timedelta(1, 2, 3, 4, 5, 6, 1)":                                                                                                                    "datetime.timedelta(days=8, seconds=21902, microseconds=4003)",
		"datetime.datetime": "<class 'datetime.datetime'>",
	}
	for src, want := range cases {
		v, err := Evaluate(src, nil)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got := Repr(v); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
	errs := []string{"datetime.datetime(2020, 13, 1)", "datetime.datetime(2020, 2, 30)", "datetime.datetime(2020, 1, 1, 25)",
		"datetime.datetime(2020)", "datetime.datetime(2020, 1, 1.5)", "datetime.datetime(2020, 1, 1, foo=1)",
		"datetime.timedelta(foo=1)", "datetime.timedelta('x')", "datetime.timedelta(1, 2, 3, 4, 5, 6, 7, 8)",
		"datetime.timedelta(1) / 0", "datetime.timedelta(1) / datetime.timedelta(0)", "datetime.timedelta(1) // datetime.timedelta(0)",
		"datetime.timedelta(1) % datetime.timedelta(0)", "datetime.timedelta(1).nope", "datetime.datetime(2020, 1, 1).nope",
		"datetime.date(2020, 1, 1).nope", "datetime.datetime.nope", "datetime.datetime(2020, 1, 1).replace(nope=1)",
		"datetime.date(2020, 13, 1)", "datetime.datetime(2020, 1, 1).weekday(1)", "datetime.timedelta(1)()",
		"datetime.datetime(2020, 1, 1)()", "datetime.date(2020, 1, 1)()", "datetime.datetime(2020, 1, 1).strftime()",
		"datetime.date(2020, 1, 1).strftime()", "datetime.datetime.fromtimestamp('x')"}
	for _, src := range errs {
		if _, err := Evaluate(src, nil); err == nil {
			t.Errorf("%s should fail", src)
		}
	}
	for _, src := range []string{"datetime.datetime.now()", "datetime.datetime.today()", "datetime.date.today()",
		"datetime.datetime.fromtimestamp(0.5)", "datetime.datetime(2020, 1, 1).timestamp()"} {
		if _, err := Evaluate(src, nil); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
	td := NewTimedelta(1500 * time.Millisecond)
	if td.Duration() != 1500*time.Millisecond || Str(td) != "0:00:01.500000" || TypeName(td) != "timedelta" {
		t.Errorf("timedelta helpers: %v %s", td.Duration(), Str(td))
	}
	if Str(NewDate(time.Date(2020, 1, 2, 3, 0, 0, 0, time.UTC))) != "2020-01-02" || TypeName(NewDatetime(time.Now())) != "datetime" {
		t.Errorf("date helpers")
	}
}

func TestStrptime(t *testing.T) {
	cases := map[[2]string]string{
		{"2014-06-11 10:07:42.5", "%Y-%m-%d %H:%M:%S.%f"}: "datetime.datetime(2014, 6, 11, 10, 7, 42, 500000)",
		{"11.6.14", "%d.%m.%y"}:                           "datetime.datetime(2014, 6, 11, 0, 0)",
		{"11.6.99", "%d.%m.%y"}:                           "datetime.datetime(1999, 6, 11, 0, 0)",
		{"Jun 11 2014  1:05 PM", "%b %d %Y %I:%M %p"}:     "datetime.datetime(2014, 6, 11, 13, 5)",
		{"june 11 2014 12:05 am", "%B %d %Y %I:%M %p"}:    "datetime.datetime(2014, 6, 11, 0, 5)",
		{"Wednesday 2014 162", "%A %Y %j"}:                "datetime.datetime(2014, 6, 11, 0, 0)",
		{"10%", "%d%%"}:                                   "datetime.datetime(1900, 1, 10, 0, 0)",
	}
	for in, want := range cases {
		dt, err := Strptime(in[0], in[1])
		if err != nil || Repr(dt) != want {
			t.Errorf("Strptime(%q, %q) = %v, %v; want %s", in[0], in[1], dt, err, want)
		}
	}
	for _, in := range [][2]string{{"x", "%Y"}, {"2014x", "%Y"}, {"2014", "%Q"}, {"2014-02-30", "%Y-%m-%d"}} {
		if _, err := Strptime(in[0], in[1]); err == nil {
			t.Errorf("Strptime(%q, %q) should fail", in[0], in[1])
		}
	}
	if v, err := Evaluate("datetime.datetime.strptime('2014', '%Y')", nil); err != nil || Repr(v) != "datetime.datetime(2014, 1, 1, 0, 0)" {
		t.Errorf("strptime via module: %v %v", v, err)
	}
	if _, err := Evaluate("datetime.datetime.strptime(1, '%Y')", nil); err == nil {
		t.Error("non-string strptime accepted")
	}
}
