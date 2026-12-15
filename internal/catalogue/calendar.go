package catalogue

import (
	"fmt"
	"strings"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/rules"
)

type Calendar struct {
	working map[time.Weekday]bool
	closed  map[string]string
}

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

func NewCalendar(c rules.Calendar) (*Calendar, error) {
	cal := &Calendar{working: map[time.Weekday]bool{}, closed: map[string]string{}}
	for _, d := range c.WorkingDays {
		wd, ok := weekdays[strings.ToLower(d)]
		if !ok {
			return nil, fmt.Errorf("calendar: unknown weekday %q", d)
		}
		cal.working[wd] = true
	}
	for _, cl := range c.Closures {
		cal.closed[cl.Date.String()] = cl.Name
	}
	return cal, nil
}

func Day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (c *Calendar) IsWorkingDay(t time.Time) bool {
	t = Day(t)
	if _, closed := c.closed[t.Format("2006-01-02")]; closed {
		return false
	}
	return c.working[t.Weekday()]
}

func (c *Calendar) ClosureName(t time.Time) (string, bool) {
	n, ok := c.closed[Day(t).Format("2006-01-02")]
	return n, ok
}

func (c *Calendar) NextWorkingDay(t time.Time) time.Time {
	t = Day(t)
	for i := 0; i < 3660 && !c.IsWorkingDay(t); i++ {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func (c *Calendar) AddWorkingDays(t time.Time, n int) time.Time {
	t = Day(t)
	for n > 0 {
		t = c.NextWorkingDay(t.AddDate(0, 0, 1))
		n--
	}
	return c.NextWorkingDay(t)
}

func (c *Calendar) WorkingDaysBetween(from, to time.Time) int {
	from, to = Day(from), Day(to)
	n := 0
	for d := from.AddDate(0, 0, 1); !d.After(to); d = d.AddDate(0, 0, 1) {
		if c.IsWorkingDay(d) {
			n++
		}
	}
	return n
}

func (c *Calendar) PrevWorkingDay(t time.Time) time.Time {
	t = Day(t)
	for i := 0; i < 3660 && !c.IsWorkingDay(t); i++ {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func (c *Calendar) SubWorkingDays(t time.Time, n int) time.Time {
	t = Day(t)
	for n > 0 {
		t = c.PrevWorkingDay(t.AddDate(0, 0, -1))
		n--
	}
	return c.PrevWorkingDay(t)
}
