package catalogue

import (
	"fmt"
	"sort"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/money"
	"adediiji.uk/uos-pike-textile-dss/internal/pricing"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
)

const Source = "capacity check"
const horizonDays = 400

type ResourceFinish struct {
	Resource string
	Minutes  float64
	Finish   time.Time
}

type PlanMode string

const (
	Earliest PlanMode = "earliest"
	Cheapest PlanMode = "cheapest"
)

type Plan struct {
	Source string
	Mode   PlanMode // "earliest" or "cheapest" when the optimiser planned

	Fallback        string
	MeetsDeadline   *bool
	OvertimeMinutes float64
	OvertimeCost    money.Pence
	Drivers         []string
	SolveMs         int
	Start           time.Time
	Finish          time.Time // last production day
	Delivery        time.Time // finish plus transit, on a working day
	ProductionDays  int       // working days from start to finish, inclusive
	TransitDays     int
	Bottleneck      string
	Resources       []ResourceFinish
}

type slot struct {
	count   int
	minutes int
	days    map[string]bool
}

func Estimate(set *rules.Set, cal *Calendar, load []pricing.ResourceLoad, from time.Time, transitDays int) (Plan, error) {
	slots, err := slots(set)
	if err != nil {
		return Plan{}, err
	}
	booked := map[string]float64{}
	for _, b := range set.Capacity.Booked {
		booked[b.Date.String()+"|"+b.Resource] += b.Minutes
	}
	util := float64(set.Capacity.PlanningUtilisationBps) / 10000

	start := cal.NextWorkingDay(from)
	plan := Plan{Source: Source, Start: start, Finish: start, TransitDays: transitDays}
	for _, l := range load {
		if l.Minutes <= 0 {
			continue
		}
		sl, ok := slots[l.Resource]
		if !ok {
			return Plan{}, fmt.Errorf("capacity: no capacity entry for resource %q", l.Resource)
		}
		remaining := l.Minutes
		day := start
		var finish time.Time
		for i := 0; i < horizonDays && remaining > 0; i++ {
			if cal.IsWorkingDay(day) && sl.days[weekday(day)] {
				free := float64(sl.count*sl.minutes)*util - booked[day.Format("2006-01-02")+"|"+l.Resource]
				if free > 0 {
					take := free
					if take > remaining {
						take = remaining
					}
					remaining -= take
					finish = day
				}
			}
			day = day.AddDate(0, 0, 1)
		}
		if remaining > 0 {
			return Plan{}, fmt.Errorf("capacity: %q has no free time within %d days", l.Resource, horizonDays)
		}
		plan.Resources = append(plan.Resources, ResourceFinish{l.Resource, l.Minutes, finish})
		if finish.After(plan.Finish) {
			plan.Finish, plan.Bottleneck = finish, l.Resource
		}
	}
	sort.Slice(plan.Resources, func(i, j int) bool { return plan.Resources[i].Finish.After(plan.Resources[j].Finish) })
	plan.ProductionDays = cal.WorkingDaysBetween(start.AddDate(0, 0, -1), plan.Finish)
	plan.Delivery = cal.AddWorkingDays(plan.Finish, transitDays)
	return plan, nil
}

func weekday(t time.Time) string { return t.Weekday().String()[:3] }

func slots(set *rules.Set) (map[string]slot, error) {
	shifts := map[string]slot{}
	for _, sh := range set.Capacity.Shifts {
		m, ok := sh.ProductiveMinutes()
		if !ok {
			return nil, fmt.Errorf("capacity: shift %q has no productive time", sh.ID)
		}
		days := map[string]bool{}
		for _, d := range sh.Days {
			days[titleDay(d)] = true
		}
		shifts[sh.ID] = slot{minutes: m, days: days}
	}
	out := map[string]slot{}
	add := func(res string, count int, shift string) error {
		s, ok := shifts[shift]
		if !ok {
			return fmt.Errorf("capacity: unknown shift %q", shift)
		}
		s.count = count
		out[res] = s
		return nil
	}
	for _, m := range set.Capacity.Machines {
		if err := add(m.ID, m.Count, m.ShiftID); err != nil {
			return nil, err
		}
	}
	for _, w := range set.Capacity.Workers {
		if err := add(rules.WorkerResource(w.ID), w.Count, w.ShiftID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func titleDay(d string) string {
	if len(d) < 3 {
		return d
	}
	return string(d[0]-32) + d[1:3]
}
