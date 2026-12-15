package suggest

import (
	"fmt"
	"sort"
	"strings"

	"adediiji.uk/uos-pike-textile-dss/internal/catalogue"
	"adediiji.uk/uos-pike-textile-dss/internal/check"
	"adediiji.uk/uos-pike-textile-dss/internal/money"
	"adediiji.uk/uos-pike-textile-dss/internal/pricing"
	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
)

type Evaluator func(quote.Spec) (*pricing.Result, catalogue.Plan, check.Result, error)

type Alternative struct {
	Kind          string
	Title         string
	Spec          quote.Spec
	Result        *pricing.Result
	Plan          catalogue.Plan
	Saving        money.Pence // base cost saved against the original, negative if dearer
	DeliveryShift int         // calendar days later (+) or earlier (-)
	Explanation   []string
	// Headline is the subject of the first explanation line, kept so the
	// explanation can be rebuilt when the delivery estimate is refreshed.
	Headline string
}

func Find(set *rules.Set, eval Evaluator, spec quote.Spec, base *pricing.Result, basePlan catalogue.Plan) []Alternative {
	var out []Alternative
	used := map[string]int{}
	for _, sw := range spec.Swatches {
		used[sw.EdgeID]++
	}
	for _, from := range set.Costing.EdgeTreatments {
		n := used[from.ID]
		if n == 0 {
			continue
		}
		for _, to := range set.Costing.EdgeTreatments {
			if to.ID == from.ID || to.EquivalenceGroup != from.EquivalenceGroup {
				continue
			}
			alt := clone(spec)
			for i := range alt.Swatches {
				if alt.Swatches[i].EdgeID == from.ID {
					alt.Swatches[i].EdgeID = to.ID
				}
			}
			title := fmt.Sprintf("%s instead of %s", to.Name, from.Name)
			if a, ok := build(eval, "edge", title, alt, base, basePlan); ok {
				a.Headline = fmt.Sprintf("%s replaces %s on %s", to.Name, from.Name, plural(n, "swatch", "swatches"))
				a.Explanation = explain(a, base, basePlan, a.Headline)
				out = append(out, a)
			}
		}
	}
	for _, lim := range set.Constraints.AllowedBinders {
		if lim.ID == spec.BinderID {
			continue
		}
		b, ok := set.Binder(lim.ID)
		cur, curOK := set.Binder(spec.BinderID)
		if !ok || !curOK || b.EquivalenceGroup != cur.EquivalenceGroup {
			continue
		}
		alt := clone(spec)
		alt.BinderID = lim.ID
		if a, ok := build(eval, "binder", "Use the "+strings.ToLower(b.Name), alt, base, basePlan); ok {
			a.Headline = "The " + strings.ToLower(b.Name) + " replaces the current binder"
			a.Explanation = explain(a, base, basePlan, a.Headline)
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Saving != out[j].Saving {
			return out[i].Saving > out[j].Saving
		}
		return out[i].Plan.Delivery.Before(out[j].Plan.Delivery)
	})
	return out
}

// Best returns the alternative with the largest positive saving, or nil.
func Best(alts []Alternative) *Alternative {
	if len(alts) > 0 && alts[0].Saving > 0 {
		return &alts[0]
	}
	return nil
}

func clone(s quote.Spec) quote.Spec {
	s.Swatches = append([]quote.Swatch(nil), s.Swatches...)
	return s
}

func build(eval Evaluator, kind, title string, spec quote.Spec, base *pricing.Result, basePlan catalogue.Plan) (Alternative, bool) {
	res, plan, chk, err := eval(spec)
	if err != nil || !chk.OK() || res == nil {
		return Alternative{}, false
	}
	return Alternative{
		Kind: kind, Title: title, Spec: spec, Result: res, Plan: plan,
		Saving:        base.BaseCost - res.BaseCost,
		DeliveryShift: int(plan.Delivery.Sub(basePlan.Delivery).Hours() / 24),
	}, true
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func minutes(r *pricing.Result) (labour, machine float64) {
	for _, l := range r.Load {
		if strings.HasPrefix(l.Resource, "worker:") {
			labour += l.Minutes
		} else {
			machine += l.Minutes
		}
	}
	return
}

func explain(a Alternative, base *pricing.Result, basePlan catalogue.Plan, what string) []string {
	var lines []string
	switch {
	case a.Saving > 0:
		lines = append(lines, fmt.Sprintf("%s, saving %s of base cost.", what, a.Saving))
	case a.Saving < 0:
		lines = append(lines, fmt.Sprintf("%s, costing %s more.", what, -a.Saving))
	default:
		lines = append(lines, what+", with no change in cost.")
	}
	bl, bm := minutes(base)
	al, am := minutes(a.Result)
	if d := bl - al; d >= 1 || d <= -1 {
		lines = append(lines, fmt.Sprintf("It needs %s labour time overall.", delta(d, "less", "more")))
	}
	if d := bm - am; d >= 1 || d <= -1 {
		lines = append(lines, fmt.Sprintf("It needs %s machine time overall.", delta(d, "less", "more")))
	}
	switch s := a.DeliveryShift; {
	case s > 0:
		lines = append(lines, fmt.Sprintf("Delivery moves %s later.", plural(s, "day", "days")))
	case s < 0:
		lines = append(lines, fmt.Sprintf("Delivery moves %s earlier.", plural(-s, "day", "days")))
	default:
		lines = append(lines, "Delivery date is unchanged.")
	}
	return lines
}

func delta(d float64, less, more string) string {
	if d < 0 {
		return fmt.Sprintf("%.0f min %s", -d, more)
	}
	return fmt.Sprintf("%.0f min %s", d, less)
}

func Refresh(a *Alternative, base *pricing.Result, basePlan, plan catalogue.Plan) {
	a.Plan = plan
	a.DeliveryShift = int(plan.Delivery.Sub(basePlan.Delivery).Hours() / 24)
	a.Explanation = explain(*a, base, basePlan, a.Headline)
}
