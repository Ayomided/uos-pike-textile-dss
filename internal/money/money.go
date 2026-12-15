package money

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Pence int64

func Round(f float64) Pence { return Pence(math.Round(f)) }

func Gross(cost Pence, marginBps int64) Pence {
	d := 10000 - marginBps
	n := int64(cost) * 10000
	return Pence((n + d/2) / d)
}

func (p Pence) Bps(bps int64) Pence {
	n := int64(p) * bps
	if n >= 0 {
		return Pence((n + 5000) / 10000)
	}
	return Pence(-((-n + 5000) / 10000))
}

func (p Pence) Int() int64 { return int64(p) }

func (p Pence) String() string {
	v := int64(p)
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	s := strconv.FormatInt(v/100, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return fmt.Sprintf("%s£%s.%02d", sign, b.String(), v%100)
}
