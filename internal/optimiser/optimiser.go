package optimiser

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/catalogue"
	"adediiji.uk/uos-pike-textile-dss/internal/money"
	"adediiji.uk/uos-pike-textile-dss/internal/pricing"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

const Source = "CP-SAT optimiser"

var workerRe = regexp.MustCompile(`worker:([a-z_]+)`)

const (
	Earliest = "earliest"
	Cheapest = "cheapest"
)

const (
	// SolverTimeout is how long the service may search (NFR: 5 seconds).
	SolverTimeout = 5 * time.Second
	maxResponse   = 4 << 20
	dateLayout    = "2006-01-02"
)

type Params struct {
	Mode string
	// From is the first date work may start.
	From time.Time
	// Expected is the date the customer wants delivery. Zero means none.
	Expected time.Time
	// TransitDays is the delivery method's transit in working days.
	TransitDays int
}

type Resource struct {
	ID               string   `json:"id"`
	CapacityMinutes  int      `json:"capacity_minutes"`
	ShiftDays        []string `json:"shift_days"`
	RatePencePerHour int64    `json:"rate_pence_per_hour"`
}

type Booked struct {
	Date     string  `json:"date"`
	Resource string  `json:"resource"`
	Minutes  float64 `json:"minutes"`
}

type Operation struct {
	ID       string  `json:"id"`
	Group    string  `json:"group"`
	Name     string  `json:"name"`
	Resource string  `json:"resource"`
	Minutes  float64 `json:"minutes"`
}

type Precedence struct {
	Before string `json:"before"`
	After  string `json:"after"`
	Kind   string `json:"kind"`
}

type Request struct {
	Mode                   string       `json:"mode"`
	Days                   []string     `json:"days"`
	DeadlineDate           string       `json:"deadline_date,omitempty"`
	SlackDays              int          `json:"slack_days"`
	PlanningUtilisationBps int64        `json:"planning_utilisation_bps"`
	OvertimeBps            int64        `json:"overtime_bps"`
	OvertimePremiumBps     int64        `json:"overtime_premium_bps"`
	TimeoutSeconds         float64      `json:"timeout_seconds"`
	Resources              []Resource   `json:"resources"`
	Booked                 []Booked     `json:"booked"`
	Operations             []Operation  `json:"operations"`
	Precedence             []Precedence `json:"precedence"`
}

type Group struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Start  string `json:"start_date"`
	Finish string `json:"finish_date"`
}

type ResourceUse struct {
	ID          string  `json:"id"`
	Minutes     float64 `json:"minutes"`
	Start       string  `json:"start_date"`
	Finish      string  `json:"finish_date"`
	Utilisation int     `json:"utilisation_pct"`
}

type Driver struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Response is the service's answer.
type Response struct {
	Status          string             `json:"status"`
	Mode            catalogue.PlanMode `json:"mode"`
	Message         string             `json:"message"`
	StartDate       string             `json:"start_date"`
	FinishDate      string             `json:"finish_date"`
	ProductionDays  int                `json:"production_days"`
	MeetsDeadline   *bool              `json:"meets_deadline"`
	OvertimeMinutes map[string]float64 `json:"overtime_minutes"`
	OvertimeCost    int64              `json:"overtime_cost_pence"`
	Groups          []Group            `json:"groups"`
	Resources       []ResourceUse      `json:"resources"`
	Drivers         []Driver           `json:"drivers"`
	SolveMs         int                `json:"solve_ms"`
}

func BuildRequest(set *rules.Set, cal *catalogue.Calendar, res *pricing.Result, p Params) (Request, error) {
	if len(res.Ops) == 0 {
		return Request{}, errors.New("optimiser: the priced quote has no operations")
	}
	if p.Mode != Earliest && p.Mode != Cheapest {
		return Request{}, fmt.Errorf("optimiser: unknown mode %q", p.Mode)
	}
	capc := &set.Capacity
	req := Request{
		Mode: p.Mode, SlackDays: capc.CheapestSlackDays, PlanningUtilisationBps: capc.PlanningUtilisationBps,
		OvertimeBps: capc.OvertimeBps, OvertimePremiumBps: capc.OvertimePremiumBps, TimeoutSeconds: SolverTimeout.Seconds(),
	}

	day := cal.NextWorkingDay(p.From)
	for len(req.Days) < capc.PlanningHorizonDays {
		if cal.IsWorkingDay(day) {
			req.Days = append(req.Days, day.Format(utils.DateFmt))
		}
		day = day.AddDate(0, 0, 1)
	}
	last := req.Days[len(req.Days)-1]

	shifts := map[string]rules.Shift{}
	for _, s := range capc.Shifts {
		shifts[s.ID] = s
	}
	add := func(id string, count int, shiftID string, rate int64) error {
		s, ok := shifts[shiftID]
		if !ok {
			return fmt.Errorf("optimiser: unknown shift %q", shiftID)
		}
		mins, ok := s.ProductiveMinutes()
		if !ok {
			return fmt.Errorf("optimiser: shift %q has no productive time", shiftID)
		}
		req.Resources = append(req.Resources, Resource{ID: id, CapacityMinutes: count * mins, ShiftDays: s.Days, RatePencePerHour: rate})
		return nil
	}
	for _, m := range capc.Machines {
		mc, ok := set.Machine(m.ID)
		if !ok {
			return Request{}, fmt.Errorf("optimiser: machine %q is not in costing", m.ID)
		}
		if err := add(m.ID, m.Count, m.ShiftID, mc.PencePerHour); err != nil {
			return Request{}, err
		}
	}
	for _, w := range capc.Workers {
		wc, ok := set.Worker(w.ID)
		if !ok {
			return Request{}, fmt.Errorf("optimiser: worker role %q is not in costing", w.ID)
		}
		rate := money.Pence(wc.PencePerHour).Bps(10000 + set.Costing.WorkerOncostBps).Int()
		if err := add(rules.WorkerResource(w.ID), w.Count, w.ShiftID, rate); err != nil {
			return Request{}, err
		}
	}

	for _, b := range capc.Booked {
		d := b.Date.String()
		if d >= req.Days[0] && d <= last && b.Minutes > 0 {
			req.Booked = append(req.Booked, Booked{Date: d, Resource: b.Resource, Minutes: b.Minutes})
		}
	}

	bases := map[string]rules.Basis{}
	names := map[string]string{}
	present := map[string]bool{}
	// A step can ask the same resource for time more than once, for example one
	// finishing run per edge treatment. The schedule needs one operation per
	// group and resource, so those are added together.
	index := map[string]int{}
	for _, o := range res.Ops {
		id := o.Group + ":" + o.Resource
		if i, ok := index[id]; ok {
			req.Operations[i].Minutes += o.Minutes
		} else {
			index[id] = len(req.Operations)
			req.Operations = append(req.Operations, Operation{ID: id, Group: o.Group, Name: o.Name, Resource: o.Resource, Minutes: o.Minutes})
		}
		bases[o.Group], names[o.Group], present[o.Group] = o.Basis, o.Name, true
	}
	req.Precedence = precedence(set, present, bases)

	if !p.Expected.IsZero() {
		req.DeadlineDate = cal.SubWorkingDays(p.Expected, p.TransitDays).Format(dateLayout)
	}
	return req, nil
}

func precedence(set *rules.Set, present map[string]bool, bases map[string]rules.Basis) []Precedence {
	var order []string
	setupDone := !present[pricing.SetupGroup]
	for _, st := range set.Costing.Steps {
		if !setupDone && st.Basis == rules.PerSwatch {
			order = append(order, pricing.SetupGroup)
			setupDone = true
		}
		if present[st.ID] {
			order = append(order, st.ID)
		}
	}
	if !setupDone {
		order = append(order, pricing.SetupGroup)
	}
	var out []Precedence
	for i := 1; i < len(order); i++ {
		a, b := order[i-1], order[i]
		kind := "fs"
		if bases[a] == rules.PerSwatch && bases[b] == rules.PerSwatch {
			kind = "pipelined"
		}
		out = append(out, Precedence{Before: a, After: b, Kind: kind})
	}
	return out
}

func (r *Response) Plan(req Request, cal *catalogue.Calendar, transitDays int) (catalogue.Plan, error) {
	start, err := time.Parse(dateLayout, r.StartDate)
	if err != nil {
		return catalogue.Plan{}, fmt.Errorf("optimiser start date %q: %w", r.StartDate, err)
	}
	finish, err := time.Parse(dateLayout, r.FinishDate)
	if err != nil {
		return catalogue.Plan{}, fmt.Errorf("optimiser finish date %q: %w", r.FinishDate, err)
	}
	if !contains(req.Days, r.FinishDate) || !cal.IsWorkingDay(finish) || finish.Before(start) {
		return catalogue.Plan{}, fmt.Errorf("optimiser returned an impossible finish date %s", r.FinishDate)
	}
	p := catalogue.Plan{
		Source: Source, Mode: r.Mode, Start: start, Finish: finish, ProductionDays: r.ProductionDays, TransitDays: transitDays,
		Delivery: cal.AddWorkingDays(finish, transitDays), MeetsDeadline: r.MeetsDeadline,
		OvertimeCost: money.Pence(r.OvertimeCost), SolveMs: r.SolveMs,
	}
	for _, m := range r.OvertimeMinutes {
		p.OvertimeMinutes += m
	}
	for _, u := range r.Resources {
		if f, err := time.Parse(dateLayout, u.Finish); err == nil {
			p.Resources = append(p.Resources, catalogue.ResourceFinish{Resource: u.ID, Minutes: u.Minutes, Finish: f})
		}
	}
	for _, d := range r.Drivers {
		p.Drivers = append(p.Drivers, workerRe.ReplaceAllString(d.Reason, "the $1 team"))
		if p.Bottleneck == "" && d.Kind == "resource" {
			p.Bottleneck = d.ID
		}
	}
	return p, nil
}

func contains(days []string, d string) bool {
	return slices.Contains(days, d)
}
