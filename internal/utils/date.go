package utils

import (
	"encoding/json/v2"
	"time"
)

const DateFmt = "2006-01-02"

func DateStr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(DateFmt)
}

func ParseDate(s string) time.Time {
	t, _ := time.Parse(DateFmt, s)
	return t
}

func TimeStr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func ParseTimeStr(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

type Date struct{ time.Time }

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == "" {
		d.Time = time.Time{}
		return nil
	}
	t, err := time.Parse(DateFmt, s)
	if err != nil {
		return err
	}
	d.Time = t
	return nil
}

func (d Date) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return json.Marshal("")
	}
	return json.Marshal(d.Format(DateFmt))
}

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.Format(DateFmt)
}

func ParseClock(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}
