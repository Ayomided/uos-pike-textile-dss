package rules

import (
	"fmt"
	"sort"
	"strings"

	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

var weekdayNames = map[string]bool{
	"mon": true,
	"tue": true,
	"wed": true,
	"thu": true,
	"fri": true,
	"sat": true,
	"sun": true,
}

type Severity string

const (
	SevError   Severity = "error"
	SevWarning Severity = "warning"
)

type Code string

const (
	CodeMissing   Code = "missing-value"
	CodeDuplicate Code = "duplicate-id"
	CodeReference Code = "bad-reference"
	CodeVersion   Code = "version-mismatch"
	CodeGap       Code = "gap"
	CodeConflict  Code = "conflict"
	CodeOrder     Code = "bad-order"
	CodeRange     Code = "out-of-range"
)

type Issue struct {
	Severity Severity
	Code     Code
	Path     string
	Message  string
}

func (i Issue) String() string {
	return fmt.Sprintf("%s [%s] %s: %s", i.Severity, i.Code, i.Path, i.Message)
}

func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SevError {
			return true
		}
	}
	return false
}

func Validate(s *Set) []Issue {
	v := &validator{}
	v.versions(s)
	v.constraints(s)
	v.costing(s)
	v.capacity(s)
	v.calendar(s)
	v.coverage(s)
	sort.SliceStable(v.issues, func(i, j int) bool { return v.issues[i].Severity < v.issues[j].Severity })
	return v.issues
}

type validator struct{ issues []Issue }

func (v *validator) versions(s *Set) {
	vs := map[string]string{
		"constraints": s.Constraints.Version, "costing": s.Costing.Version,
		"capacity": s.Capacity.Version, "calendar": s.Calendar.Version,
	}
	for name, ver := range vs {
		if ver == "" {
			v.err(CodeMissing, name+".version", "version is empty")
		}
		if ver != s.Costing.Version {
			v.err(CodeVersion, name+".version", "is %q but costing is %q", ver, s.Costing.Version)
		}
	}
	eff := map[string]utils.Date{
		"constraints": s.Constraints.EffectiveFrom, "costing": s.Costing.EffectiveFrom,
		"capacity": s.Capacity.EffectiveFrom, "calendar": s.Calendar.EffectiveFrom,
	}
	for name, d := range eff {
		if d.IsZero() {
			v.err(CodeMissing, name+".effective_from", "effective date is empty")
		} else if !d.Equal(s.Costing.EffectiveFrom.Time) {
			v.err(CodeVersion, name+".effective_from", "is %s but costing is %s", d, s.Costing.EffectiveFrom)
		}
	}
}

func (v *validator) constraints(s *Set) {
	c := &s.Constraints
	pos := func(path string, n int) {
		if n < 1 {
			v.err(CodeRange, "constraints."+path, "must be at least 1, got %d", n)
		}
	}
	pos("min_swatches_per_book", c.MinSwatchesPerBook)
	pos("max_distinct_swatches_per_book", c.MaxDistinctSwatchesPerBook)
	pos("max_colourways", c.MaxColourways)
	pos("min_books", c.MinBooks)
	pos("max_books", c.MaxBooks)
	if c.MaxDistinctSwatchesPerBook < c.MinSwatchesPerBook {
		v.err(CodeConflict, "constraints", "max distinct swatches %d is below the minimum %d", c.MaxDistinctSwatchesPerBook, c.MinSwatchesPerBook)
	}
	if c.MaxBooks < c.MinBooks {
		v.err(CodeConflict, "constraints", "max books %d is below min books %d", c.MaxBooks, c.MinBooks)
	}
	z := c.SwatchSizeMM
	if z.MinWidth < 1 || z.MinHeight < 1 || z.MaxWidth < z.MinWidth || z.MaxHeight < z.MinHeight {
		v.err(CodeRange, "constraints.swatch_size_mm", "size range is empty or invalid: %+v", z)
	}
	if e := c.ExceptionDetection; e.SwatchTolerancePct < 1 || e.SwatchTolerancePct > 100 || e.BooksFactor < 1 || e.MinSimilar < 3 || e.Threshold <= 0 {
		v.err(CodeRange, "constraints.exception_detection", "needs a swatch tolerance of 1 to 100 percent, a books factor of at least 1, at least 3 similar jobs and a positive threshold, got %+v", e)
	}
	if len(c.AllowedBinders) == 0 {
		v.err(CodeMissing, "constraints.allowed_binders", "at least one binder must be allowed")
	}
	uniqueIDs(v, "constraints.allowed_binders", c.AllowedBinders, func(b BinderLimit) string { return b.ID })
	for i, b := range c.AllowedBinders {
		p := fmt.Sprintf("constraints.allowed_binders[%d]", i)
		if _, ok := s.Binder(b.ID); !ok {
			v.err(CodeReference, p, "binder %q has no costing entry", b.ID)
		}
		if b.MaxSwatches < c.MinSwatchesPerBook {
			v.err(CodeConflict, p, "binder %q holds %d swatches, below the minimum of %d", b.ID, b.MaxSwatches, c.MinSwatchesPerBook)
		}
	}
	classes := map[string]bool{}
	for _, m := range s.Costing.Materials {
		classes[m.FabricClass] = true
	}
	uniqueIDs(v, "constraints.forbidden_combinations", c.ForbiddenCombinations, func(x Combination) string { return x.ID })
	for i, x := range c.ForbiddenCombinations {
		p := fmt.Sprintf("constraints.forbidden_combinations[%d]", i)
		if x.FabricClass == "" && x.Edge == "" && x.Binder == "" {
			v.err(CodeConflict, p, "%s has no selector and would forbid every configuration", x.ID)
		}
		if x.Message == "" {
			v.err(CodeMissing, p, "%s needs a message so the designer knows why", x.ID)
		}
		if x.FabricClass != "" && !classes[x.FabricClass] {
			v.err(CodeReference, p, "fabric class %q matches no material", x.FabricClass)
		}
		if x.Edge != "" {
			if _, ok := s.Edge(x.Edge); !ok {
				v.err(CodeReference, p, "edge treatment %q does not exist", x.Edge)
			}
		}
		if x.Binder != "" {
			if _, ok := s.BinderLimit(x.Binder); !ok {
				v.err(CodeReference, p, "binder %q is not an allowed binder", x.Binder)
			}
		}
	}
}

func (v *validator) costing(s *Set) {
	c := &s.Costing
	if c.Currency == "" {
		v.err(CodeMissing, "costing.currency", "currency is empty")
	}
	if c.VATBps < 0 || c.VATBps > 10000 {
		v.err(CodeRange, "costing.vat_bps", "must be 0 to 10000, got %d", c.VATBps)
	}
	if c.WorkerOncostBps < 0 {
		v.err(CodeRange, "costing.worker_oncost_bps", "must not be negative")
	}
	if c.QuoteValidityDays < 1 {
		v.err(CodeRange, "costing.quote_validity_days", "must be at least 1")
	}
	roles := uniqueIDs(v, "costing.workers", c.Workers, func(w Worker) string { return w.ID.String() })
	for i, w := range c.Workers {
		if w.PencePerHour <= 0 {
			v.err(CodeMissing, fmt.Sprintf("costing.workers[%d]", i), "rate for %q must be positive", w.ID)
		}
	}
	if !roles[c.SetupWorkerRole.String()] {
		v.err(CodeReference, "costing.setup_worker_role", "role %q is not a worker", c.SetupWorkerRole)
	}
	machines := uniqueIDs(v, "costing.machines", c.Machines, func(m Machine) string { return m.ID })
	for i, m := range c.Machines {
		if m.PencePerHour <= 0 {
			v.err(CodeMissing, fmt.Sprintf("costing.machines[%d]", i), "rate for %q must be positive", m.ID)
		}
		if m.SetupMinutes < 0 {
			v.err(CodeRange, fmt.Sprintf("costing.machines[%d]", i), "setup minutes must not be negative")
		}
	}
	diffs := uniqueIDs(v, "costing.difficulties", c.Difficulties, func(d Difficulty) string { return d.ID })
	for i, d := range c.Difficulties {
		if d.Label == "" || d.Score < 0 || d.Score > 100 {
			v.err(CodeRange, fmt.Sprintf("costing.difficulties[%d]", i), "needs a label and a score from 0 to 100")
		}
	}
	uniqueIDs(v, "costing.materials", c.Materials, func(m Material) string { return m.ID })
	for i, m := range c.Materials {
		p := fmt.Sprintf("costing.materials[%d]", i)
		if m.CostPencePerM2 <= 0 || m.GSM <= 0 || m.FabricClass == "" {
			v.err(CodeMissing, p, "%q needs a positive cost, a positive gsm and a fabric class", m.ID)
		}
		if m.WastageBps < 0 || m.WastageBps > 10000 {
			v.err(CodeRange, p, "wastage must be 0 to 10000 bps, got %d", m.WastageBps)
		}
		if !diffs[m.Difficulty] {
			v.err(CodeReference, p, "difficulty %q does not exist", m.Difficulty)
		}
	}
	uniqueIDs(v, "costing.edge_treatments", c.EdgeTreatments, func(e EdgeTreatment) string { return e.ID })
	for i, e := range c.EdgeTreatments {
		p := fmt.Sprintf("costing.edge_treatments[%d]", i)
		if e.EquivalenceGroup == "" {
			v.err(CodeMissing, p, "%q needs an equivalence group so suggestions only swap like for like", e.ID)
		}
		if e.WorkerMinPerSwatch <= 0 && e.MachineMinPerSwatch <= 0 {
			v.err(CodeMissing, p, "%q has no time", e.ID)
		}
		if e.MachineMinPerSwatch > 0 && !machines[e.MachineID] {
			v.err(CodeReference, p, "%q uses machine %q which does not exist", e.ID, e.MachineID)
		}
		if e.ChangeoverMinutes > 0 && !machines[e.MachineID] {
			v.err(CodeReference, p, "%q has a changeover but no machine", e.ID)
		}
	}
	binders := uniqueIDs(v, "costing.binders", c.Binders, func(b Binder) string { return b.ID })
	for i, b := range c.Binders {
		if b.EquivalenceGroup == "" {
			v.err(CodeMissing, fmt.Sprintf("costing.binders[%d]", i), "%q needs an equivalence group so suggestions only swap like for like", b.ID)
		}
		if b.CostPence <= 0 || b.WeightGrams <= 0 {
			v.err(CodeMissing, fmt.Sprintf("costing.binders[%d]", i), "%q needs a positive cost and weight", b.ID)
		}
		if _, ok := s.BinderLimit(b.ID); !ok {
			v.warn(CodeReference, fmt.Sprintf("costing.binders[%d]", i), "%q is priced but not in the allowed binders", b.ID)
		}
	}
	_ = binders
	if len(c.Steps) == 0 {
		v.err(CodeMissing, "costing.steps", "no production steps")
	}
	uniqueIDs(v, "costing.steps", c.Steps, func(st Step) string { return st.ID })
	fromEdge := 0
	for i, st := range c.Steps {
		p := fmt.Sprintf("costing.steps[%d]", i)
		switch st.Basis {
		case PerJob, PerBook, PerDesign, PerSwatch, PerColourway:
		default:
			v.err(CodeRange, p, "%q has unknown basis %q", st.ID, st.Basis)
		}
		if st.FromEdge {
			fromEdge++
		} else if st.WorkerMin <= 0 && st.MachineMin <= 0 {
			v.err(CodeMissing, p, "%q has no time", st.ID)
		}
		if (st.WorkerMin > 0 || st.FromEdge) && !roles[st.WorkerRole.String()] {
			v.err(CodeReference, p, "%q uses worker role %q which does not exist", st.ID, st.WorkerRole)
		}
		if st.MachineMin > 0 && !machines[st.MachineID] {
			v.err(CodeReference, p, "%q uses machine %q which does not exist", st.ID, st.MachineID)
		}
	}
	if fromEdge != 1 {
		v.err(CodeConflict, "costing.steps", "exactly one step must take its time from the edge treatment, found %d", fromEdge)
	}
	if cw := c.ColourwayComplexity; cw.FreeColourways < 0 || cw.BpsPerExtra < 0 {
		v.err(CodeRange, "costing.colourway_complexity", "values must not be negative")
	}
	v.priceBreaks(c)
	v.margin(s)
	if c.Packaging.PencePerBook < 0 || c.Packaging.WeightGramsPerBook < 0 {
		v.err(CodeRange, "costing.packaging", "values must not be negative")
	}
	uniqueIDs(v, "costing.shipping", c.Shipping, func(m ShippingMethod) string { return m.ID })
	if len(c.Shipping) == 0 {
		v.err(CodeMissing, "costing.shipping", "no shipping methods")
	}
	for i, m := range c.Shipping {
		p := fmt.Sprintf("costing.shipping[%d]", i)
		if len(m.Bands) == 0 {
			v.err(CodeMissing, p, "%q has no weight bands", m.ID)
		}
		for j, b := range m.Bands {
			if b.UpToKg <= 0 || b.Pence <= 0 {
				v.err(CodeMissing, p, "%q band %d needs a positive weight and price", m.ID, j)
			}
			if j > 0 && (b.UpToKg <= m.Bands[j-1].UpToKg || b.Pence < m.Bands[j-1].Pence) {
				v.err(CodeOrder, p, "%q bands must rise in weight and not fall in price", m.ID)
			}
		}
		if m.PerKgOverPence <= 0 {
			v.err(CodeGap, p, "%q has no per-kg price above its last band, so heavy orders are unpriced", m.ID)
		}
	}
}

func (v *validator) capacity(s *Set) {
	c := &s.Capacity
	if c.PlanningUtilisationBps < 1 || c.PlanningUtilisationBps > 10000 {
		v.err(CodeRange, "capacity.planning_utilisation_bps", "must be 1 to 10000")
	}
	if c.OvertimeBps < 0 || c.OvertimeBps > 10000 {
		v.err(CodeRange, "capacity.overtime_bps", "must be 0 to 10000, got %d", c.OvertimeBps)
	}
	if c.OvertimePremiumBps < 0 {
		v.err(CodeRange, "capacity.overtime_premium_bps", "must not be negative")
	}
	if c.OvertimeBps > 0 && c.OvertimePremiumBps == 0 {
		v.warn(CodeGap, "capacity.overtime_premium_bps", "overtime is allowed but costs nothing extra, so the optimiser will always prefer it")
	}
	if c.PlanningHorizonDays < 1 || c.PlanningHorizonDays > 365 {
		v.err(CodeRange, "capacity.planning_horizon_days", "must be 1 to 365, got %d", c.PlanningHorizonDays)
	}
	if c.CheapestSlackDays < 0 {
		v.err(CodeRange, "capacity.cheapest_slack_days", "must not be negative")
	}
	shifts := uniqueIDs(v, "capacity.shifts", c.Shifts, func(x Shift) string { return x.ID })
	for i, sh := range c.Shifts {
		p := fmt.Sprintf("capacity.shifts[%d]", i)
		if _, ok := sh.ProductiveMinutes(); !ok {
			v.err(CodeRange, p, "shift %q has no productive time (start %q end %q break %d)", sh.ID, sh.Start, sh.End, sh.BreakMinutes)
		}
		for _, d := range sh.Days {
			if !weekdayNames[d] {
				v.err(CodeRange, p, "unknown weekday %q", d)
			}
		}
	}
	have := map[string]bool{}
	for i, m := range c.Machines {
		p := fmt.Sprintf("capacity.machines[%d]", i)
		if _, ok := s.Machine(m.ID); !ok {
			v.err(CodeReference, p, "machine %q is not in costing", m.ID)
		}
		if m.Count < 1 {
			v.err(CodeRange, p, "%q needs at least one unit", m.ID)
		}
		if !shifts[m.ShiftID] {
			v.err(CodeReference, p, "shift %q does not exist", m.ShiftID)
		}
		have[m.ID] = true
	}
	for i, w := range c.Workers {
		p := fmt.Sprintf("capacity.workers[%d]", i)
		if _, ok := s.Worker(w.ID); !ok {
			v.err(CodeReference, p, "worker role %q is not in costing", w.ID)
		}
		if w.Count < 1 {
			v.err(CodeRange, p, "%q needs at least one person", w.ID)
		}
		if !shifts[w.ShiftID] {
			v.err(CodeReference, p, "shift %q does not exist", w.ShiftID)
		}
		have[WorkerResource(w.ID)] = true
	}
	need := map[string]string{}
	for _, st := range s.Costing.Steps {
		if st.MachineMin > 0 {
			need[st.MachineID] = "step " + st.ID
		}
		if st.WorkerMin > 0 || st.FromEdge {
			need[WorkerResource(st.WorkerRole)] = "step " + st.ID
		}
	}
	for _, e := range s.Costing.EdgeTreatments {
		if e.MachineID != "" {
			need[e.MachineID] = "edge treatment " + e.ID
		}
	}
	need[WorkerResource(s.Costing.SetupWorkerRole)] = "setup"
	for res, why := range need {
		if !have[res] {
			v.err(CodeGap, "capacity", "resource %q is used by %s but has no capacity entry", res, why)
		}
	}
	for i, b := range c.Booked {
		if !have[b.Resource] {
			v.err(CodeReference, fmt.Sprintf("capacity.booked[%d]", i), "unknown resource %q", b.Resource)
			break
		}
		if b.Minutes < 0 || b.Date.IsZero() {
			v.err(CodeRange, fmt.Sprintf("capacity.booked[%d]", i), "needs a date and non-negative minutes")
			break
		}
	}
}

func (v *validator) calendar(s *Set) {
	c := &s.Calendar
	if len(c.WorkingDays) == 0 {
		v.err(CodeMissing, "calendar.working_days", "no working days")
	}
	for _, d := range c.WorkingDays {
		if !weekdayNames[strings.ToLower(d)] {
			v.err(CodeRange, "calendar.working_days", "unknown weekday %q", d)
		}
	}
	seen := map[string]bool{}
	for i, cl := range c.Closures {
		p := fmt.Sprintf("calendar.closures[%d]", i)
		if cl.Date.IsZero() || cl.Name == "" {
			v.err(CodeMissing, p, "closure needs a date and a name")
			continue
		}
		if seen[cl.Date.String()] {
			v.err(CodeDuplicate, p, "closure on %s listed twice", cl.Date)
		}
		seen[cl.Date.String()] = true
	}
}

// coverage reports configurations that no rule leaves open: a material with no
// permitted edge and binder pairing could never be quoted.
func (v *validator) coverage(s *Set) {
	for _, m := range s.Costing.Materials {
		ok := false
		for _, e := range s.Costing.EdgeTreatments {
			for _, b := range s.Constraints.AllowedBinders {
				if Forbidden(s, m.FabricClass, e.ID, b.ID) == nil {
					ok = true
				}
			}
		}
		if !ok {
			v.err(CodeGap, "constraints.forbidden_combinations", "material %q has no permitted edge treatment and binder pairing", m.ID)
		}
	}
	for _, e := range s.Costing.EdgeTreatments {
		ok := false
		for _, m := range s.Costing.Materials {
			for _, b := range s.Constraints.AllowedBinders {
				if Forbidden(s, m.FabricClass, e.ID, b.ID) == nil {
					ok = true
				}
			}
		}
		if !ok {
			v.warn(CodeGap, "constraints.forbidden_combinations", "edge treatment %q can never be used", e.ID)
		}
	}
}

func uniqueIDs[T any](v *validator, path string, items []T, id func(T) string) map[string]bool {
	seen := map[string]bool{}
	for i, it := range items {
		k := id(it)
		p := fmt.Sprintf("%s[%d]", path, i)
		switch {
		case k == "":
			v.err(CodeMissing, p, "id is empty")
		case seen[k]:
			v.err(CodeDuplicate, p, "duplicate id %q", k)
		}
		seen[k] = true
	}
	return seen
}

func (s Shift) ProductiveMinutes() (int, bool) {
	a, ok1 := utils.ParseClock(s.Start)
	b, ok2 := utils.ParseClock(s.End)
	if !ok1 || !ok2 || b <= a {
		return 0, false
	}
	m := b - a - s.BreakMinutes
	return m, m > 0
}

func Forbidden(s *Set, fabricClass, edge, binder string) *Combination {
	for _, com := range s.Constraints.ForbiddenCombinations {
		c := &com
		if (c.FabricClass == "" || c.FabricClass == fabricClass) &&
			(c.Edge == "" || c.Edge == edge) &&
			(c.Binder == "" || c.Binder == binder) {
			return c
		}
	}
	return nil
}

func (v *validator) priceBreaks(c *Costing) {
	pb := c.MaterialPriceBreaks
	if len(pb) == 0 {
		v.err(CodeMissing, "costing.material_price_breaks", "at least one break is needed, starting at 0 m2")
		return
	}
	if pb[0].FromM2 != 0 {
		v.err(CodeGap, "costing.material_price_breaks", "first break starts at %g m2, leaving smaller orders without a price tier", pb[0].FromM2)
	}
	for i, b := range pb {
		p := fmt.Sprintf("costing.material_price_breaks[%d]", i)
		if b.DiscountBps < 0 || b.DiscountBps > 10000 {
			v.err(CodeRange, p, "discount must be 0 to 10000 bps")
		}
		if i > 0 && b.FromM2 <= pb[i-1].FromM2 {
			v.err(CodeOrder, p, "breaks must rise in area")
		}
		if i > 0 && b.DiscountBps < pb[i-1].DiscountBps {
			v.err(CodeConflict, p, "a larger order gets a smaller discount than the tier below")
		}
	}
}

func (v *validator) margin(s *Set) {
	m := &s.Costing.Margin
	if m.FloorBps < 0 || m.FloorBps >= 10000 {
		v.err(CodeRange, "costing.margin.floor_bps", "must be 0 to 9999, got %d", m.FloorBps)
	}
	if m.RushWithinWorkDays < 1 {
		v.err(CodeRange, "costing.margin.rush_within_working_days", "must be at least 1")
	}
	if len(m.VolumeTiers) == 0 {
		v.err(CodeMissing, "costing.margin.volume_tiers", "at least one tier is needed")
	} else if m.VolumeTiers[0].FromBooks > s.Constraints.MinBooks {
		v.err(CodeGap, "costing.margin.volume_tiers", "first tier starts at %d books but orders may be as small as %d", m.VolumeTiers[0].FromBooks, s.Constraints.MinBooks)
	}
	for i, t := range m.VolumeTiers {
		p := fmt.Sprintf("costing.margin.volume_tiers[%d]", i)
		if t.MarginBps < 0 || t.MarginBps >= 10000 {
			v.err(CodeRange, p, "margin must be 0 to 9999 bps")
		}
		if i > 0 && t.FromBooks <= m.VolumeTiers[i-1].FromBooks {
			v.err(CodeOrder, p, "tiers must rise in volume")
		}
	}
	if len(m.CustomerTiers) == 0 {
		v.err(CodeMissing, "costing.margin.customer_tiers", "at least one customer tier is needed")
	}
	uniqueIDs(v, "costing.margin.customer_tiers", m.CustomerTiers, func(t CustomerTier) string { return t.ID })
	if _, ok := s.CustomerTier("standard"); !ok {
		v.err(CodeGap, "costing.margin.customer_tiers", "no %q tier, which is the default for new customers", "standard")
	}
}

func (v *validator) add(sev Severity, code Code, path, format string, args ...any) {
	v.issues = append(v.issues, Issue{sev, code, path, fmt.Sprintf(format, args...)})
}
func (v *validator) err(code Code, path, format string, args ...any) {
	v.add(SevError, code, path, format, args...)
}
func (v *validator) warn(code Code, path, format string, args ...any) {
	v.add(SevWarning, code, path, format, args...)
}
