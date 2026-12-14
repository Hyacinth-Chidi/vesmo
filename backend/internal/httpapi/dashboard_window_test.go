package httpapi

import (
	"testing"
	"time"
)

func TestDashboardWindow(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 20, 0, 0, wat) // a Monday
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, wat) }
	firstAt := func(ago time.Duration) func() (time.Time, bool, error) {
		return func() (time.Time, bool, error) { return now.Add(-ago), true, nil }
	}
	none := func() (time.Time, bool, error) { return time.Time{}, false, nil }
	p := func(t time.Time) *time.Time { return &t }

	cases := []struct {
		period     string
		first      func() (time.Time, bool, error)
		from       time.Time
		bucket     string
		start, end time.Time
		prevFrom   *time.Time
	}{
		{"today", none, day(2026, 12, 14), "hour", day(2026, 12, 14), time.Date(2026, 12, 14, 9, 0, 0, 0, wat),
			p(day(2026, 12, 14).Add(-(9*time.Hour + 20*time.Minute)))},
		{"7d", none, now.AddDate(0, 0, -7), "day", day(2026, 12, 8), day(2026, 12, 14), p(now.AddDate(0, 0, -14))},
		{"30d", none, now.AddDate(0, 0, -30), "day", day(2026, 11, 15), day(2026, 12, 14), p(now.AddDate(0, 0, -60))},
		{"", none, now.AddDate(0, 0, -30), "day", day(2026, 11, 15), day(2026, 12, 14), p(now.AddDate(0, 0, -60))},
		{"all", firstAt(100 * 24 * time.Hour), time.Unix(0, 0), "week", day(2026, 8, 31), day(2026, 12, 14), nil},
		{"all", firstAt(400 * 24 * time.Hour), time.Unix(0, 0), "month", day(2025, 11, 1), day(2026, 12, 1), nil},
		{"all", none, time.Unix(0, 0), "day", day(2026, 12, 14), day(2026, 12, 14), nil},
	}
	for _, c := range cases {
		w, ok, err := dashboardWindow(c.period, now, c.first)
		if err != nil || !ok {
			t.Fatalf("%q: ok=%v err=%v", c.period, ok, err)
		}
		if !w.from.Equal(c.from) || w.bucket != c.bucket || !w.start.Equal(c.start) || !w.end.Equal(c.end) {
			t.Errorf("%q: got from %v bucket %s start %v end %v; want %v %s %v %v",
				c.period, w.from.In(wat), w.bucket, w.start.In(wat), w.end.In(wat), c.from.In(wat), c.bucket, c.start, c.end)
		}
		if (w.prevFrom == nil) != (c.prevFrom == nil) || (w.prevFrom != nil && !w.prevFrom.Equal(*c.prevFrom)) {
			t.Errorf("%q: prevFrom = %v, want %v", c.period, w.prevFrom, c.prevFrom)
		}
	}
	if _, ok, _ := dashboardWindow("bad", now, none); ok {
		t.Error("bad period accepted")
	}
}
