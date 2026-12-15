package pricing

import (
	"fmt"
	"math"
	"sort"

	"adediiji.uk/uos-pike-textile-dss/internal/money"
	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

type row struct {
	sw   quote.Swatch
	mat  *rules.Material
	edge *rules.EdgeTreatment
	diff *rules.Difficulty
}

type engine struct {
	set  *rules.Set
	c    *rules.Costing
	spec quote.Spec
	rows []row
	res  *Result
	load map[string]float64
}

func ref(kind, id string) string { return "costing:" + kind + ":" + id }

func (e *engine) add(g Group, desc string, amt money.Pence, rule string, in ...KV) {
	e.res.Lines = append(e.res.Lines, Line{g, desc, amt, rule, in})
}

func Price(set *rules.Set, spec quote.Spec) (*Result, error) {
	e := &engine{set: set, c: &set.Costing, spec: spec, load: map[string]float64{}}
	e.res = &Result{RuleSetVersion: set.Version(), Books: spec.Books, Colourways: spec.Colourways(), Swatches: len(spec.Swatches)}

	if err := e.resolve(); err != nil {
		return nil, err
	}
	e.materials()
	e.steps()
	e.setup()
	e.complexity()
	for _, g := range BaseGroups {
		e.res.BaseCost += e.res.Subtotal(g)
	}
	if spec.Books > 0 {
		e.res.SetupPerBook = money.Round(float64(e.res.Subtotal(GroupSetup)) / float64(spec.Books))
	}
	if err := e.issue(); err != nil {
		return nil, err
	}
	for r, m := range e.load {
		e.res.Load = append(e.res.Load, ResourceLoad{r, m})
	}
	sort.Slice(e.res.Load, func(i, j int) bool { return e.res.Load[i].Resource < e.res.Load[j].Resource })
	return e.res, nil
}

func (e *engine) resolve() error {
	s := e.spec
	if s.Books < 1 {
		return ErrNoNegativeBooks
	}
	if len(s.Swatches) == 0 {
		return ErrAtleatOneSwatch
	}
	if s.WidthMM < 1 || s.HeightMM < 1 {
		return ErrNoNegativeSwatchSize
	}
	score, n := 0, 0
	for i, sw := range s.Swatches {
		m, ok := e.set.Material(sw.MaterialID)
		if !ok {
			return fmt.Errorf("pricing: swatch %d: unknown material %q", i+1, sw.MaterialID)
		}
		ed, ok := e.set.Edge(sw.EdgeID)
		if !ok {
			return fmt.Errorf("pricing: swatch %d: unknown edge treatment %q", i+1, sw.EdgeID)
		}
		d, ok := e.set.Difficulty(m.Difficulty)
		if !ok {
			return fmt.Errorf("pricing: material %q: unknown difficulty %q", m.ID, m.Difficulty)
		}
		e.rows = append(e.rows, row{sw, m, ed, d})
		score += d.Score
		n++
	}
	if _, ok := e.set.Binder(s.BinderID); !ok {
		return fmt.Errorf("pricing: unknown binder %q", s.BinderID)
	}
	if _, ok := e.set.ShippingMethod(s.ShippingMethodID); !ok {
		return fmt.Errorf("pricing: unknown shipping method %q", s.ShippingMethodID)
	}
	avg := int(math.Round(float64(score) / float64(n)))
	e.res.DifficultyScore = avg
	e.res.DifficultyLabel = e.nearestDifficulty(avg)
	return nil
}
func (e *engine) materials() {
	books := e.spec.Books
	area := e.areaM2()
	var total float64
	var swatchSum money.Pence
	for i, r := range e.rows {
		eff := area * (1 + float64(r.mat.WastageBps)/10000)
		m2 := eff * float64(books)
		total += m2
		amt := money.Round(m2 * float64(r.mat.CostPencePerM2))
		swatchSum += amt
		e.add(GroupMaterial,
			fmt.Sprintf("Swatch %d: %s", i+1, r.mat.Name),
			amt,
			ref("materials", r.mat.ID),
			KV{
				"area per swatch",
				utils.Float(area, 4) + " m2",
			},
			KV{
				"wastage",
				utils.Percent(r.mat.WastageBps),
			},
			KV{
				"copies",
				fmt.Sprint(books),
			},
			KV{"cost",
				money.Pence(r.mat.CostPencePerM2).String() + " per m2",
			})
	}

	var brk rules.PriceBreak
	for _, b := range e.c.MaterialPriceBreaks {
		if total >= b.FromM2 && b.FromM2 >= brk.FromM2 {
			brk = b
		}
	}
	if brk.DiscountBps > 0 {
		disc := swatchSum.Bps(brk.DiscountBps)
		e.add(
			GroupMaterial,
			"Volume price break",
			-disc,
			ref("material_price_breaks",
				utils.Float(brk.FromM2, 0)+"m2"),
			KV{
				"total fabric",
				utils.Float(total, 3) + " m2",
			},
			KV{
				"break from",
				utils.Float(brk.FromM2, 0) + " m2",
			},
			KV{
				"discount",
				utils.Percent(brk.DiscountBps),
			},
		)
	}
	b, _ := e.set.Binder(e.spec.BinderID)
	e.add(GroupMaterial, "Binders: "+b.Name, money.Pence(b.CostPence*int64(books)), ref("binders", b.ID),
		KV{"books", fmt.Sprint(books)}, KV{"unit cost", money.Pence(b.CostPence).String()})
}

func (e *engine) steps() {
	for _, st := range e.c.Steps {
		if st.FromEdge {
			count := map[string]int{}
			for _, r := range e.rows {
				count[r.edge.ID]++
			}
			for _, ed := range e.c.EdgeTreatments {
				n := float64(count[ed.ID]) * float64(e.spec.Books)
				if n == 0 {
					continue
				}
				e.timeLines(st, fmt.Sprintf("%s: %s", st.Name, ed.Name), ref("steps", st.ID)+" "+ref("edge_treatments", ed.ID),
					n*ed.WorkerMinPerSwatch, n*ed.MachineMinPerSwatch, ed.MachineID, KV{"swatch copies", utils.Float(n, 0)})
			}
			continue
		}
		q := e.qty(st.Basis)
		e.timeLines(st, st.Name, ref("steps", st.ID), q*st.WorkerMin, q*st.MachineMin, st.MachineID,
			KV{"units", utils.Float(q, 0) + " " + string(st.Basis)})
	}
}

func (e *engine) setup() {
	rate := e.rate(e.c.SetupWorkerRole)
	used := map[string]bool{}
	for r := range e.load {
		used[r] = true
	}
	for _, m := range e.c.Machines {
		if !used[m.ID] || m.SetupMinutes <= 0 {
			continue
		}
		amt := money.Round(m.SetupMinutes * float64(m.PencePerHour+rate) / 60)
		e.load[m.ID] += m.SetupMinutes
		e.load[rules.WorkerResource(e.c.SetupWorkerRole)] += m.SetupMinutes
		e.setupOps(m.ID, m.SetupMinutes)
		e.add(GroupSetup, "Set up "+m.Name, amt, ref("machines", m.ID),
			KV{"minutes", utils.Float(m.SetupMinutes, 1)}, KV{"machine rate", money.Pence(m.PencePerHour).String() + " per hour"},
			KV{"setup worker", e.c.SetupWorkerRole.String()})
	}
	edgeUsed := map[string]bool{}
	for _, r := range e.rows {
		edgeUsed[r.edge.ID] = true
	}
	for _, ed := range e.c.EdgeTreatments {
		if !edgeUsed[ed.ID] || ed.ChangeoverMinutes <= 0 {
			continue
		}
		m, _ := e.set.Machine(ed.MachineID)
		amt := money.Round(ed.ChangeoverMinutes * float64(m.PencePerHour+rate) / 60)
		e.load[m.ID] += ed.ChangeoverMinutes
		e.load[rules.WorkerResource(e.c.SetupWorkerRole)] += ed.ChangeoverMinutes
		e.setupOps(m.ID, ed.ChangeoverMinutes)
		e.add(GroupSetup, "Changeover for "+ed.Name, amt, ref("edge_treatments", ed.ID),
			KV{"minutes", utils.Float(ed.ChangeoverMinutes, 1)}, KV{"machine", m.Name})
	}
}

func (e *engine) complexity() {
	base := e.res.Subtotal(GroupLabour) + e.res.Subtotal(GroupMachine)
	n := int64(len(e.rows))
	var dsum, esum int64
	for _, r := range e.rows {
		dsum += r.diff.ComplexityBps
		esum += r.edge.ComplexityBps
	}
	dAvg := (dsum + n/2) / n
	eAvg := (esum + n/2) / n
	extra := max(int64(e.res.Colourways-e.c.ColourwayComplexity.FreeColourways), 0)
	cBps := extra * e.c.ColourwayComplexity.BpsPerExtra
	e.res.ComplexityBps = dAvg + cBps + eAvg
	in := KV{"applies to", "labour and machine " + base.String()}
	e.add(GroupComplexity, "Material difficulty", base.Bps(dAvg), ref("difficulties", "average"), in, KV{"average uplift", utils.Percent(dAvg)})
	e.add(GroupComplexity, "Colourway count", base.Bps(cBps), ref("colourway_complexity", "colourways"), in,
		KV{"colourways", fmt.Sprint(e.res.Colourways)}, KV{"free", fmt.Sprint(e.c.ColourwayComplexity.FreeColourways)}, KV{"uplift", utils.Percent(cBps)})
	e.add(GroupComplexity, "Edge treatment", base.Bps(eAvg), ref("edge_treatments", "average"), in, KV{"average uplift", utils.Percent(eAvg)})
}

func (e *engine) issue() error {
	r := e.res
	bps, why := e.marginBps()
	if bps < 0 || bps >= 10000 {
		return fmt.Errorf("pricing: margin %d bps is outside 0 to 9999", bps)
	}
	r.MarginBps = bps
	r.Price = money.Gross(r.BaseCost, bps)
	r.MarginAmount = r.Price - r.BaseCost
	e.add(GroupMargin, "Margin", r.MarginAmount, ref("margin", "rules"),
		KV{"margin", utils.Percent(bps) + " of price"}, KV{"made of", why}, KV{"base cost", r.BaseCost.String()})
	floor := e.c.Margin.FloorBps
	if bps < floor {
		r.RequiresApproval = true
		r.ApprovalReason = fmt.Sprintf("Margin %s is below the %s floor. A manager must approve.", utils.Percent(bps), utils.Percent(floor))
	}

	b, _ := e.set.Binder(e.spec.BinderID)
	grams := float64(e.spec.Books) * float64(b.WeightGrams+e.c.Packaging.WeightGramsPerBook)
	for _, row := range e.rows {
		grams += e.areaM2() * float64(row.mat.GSM) * float64(e.spec.Books)
	}
	r.WeightKg = grams / 1000
	r.Packaging = money.Pence(e.c.Packaging.PencePerBook * int64(e.spec.Books))
	e.add(GroupPackaging, "Packaging", r.Packaging, ref("packaging", "per_book"),
		KV{"books", fmt.Sprint(e.spec.Books)}, KV{"per book", money.Pence(e.c.Packaging.PencePerBook).String()})

	sm, _ := e.set.ShippingMethod(e.spec.ShippingMethodID)
	r.Shipping = shippingCost(sm, r.WeightKg)
	e.add(GroupShipping, "Shipping: "+sm.Name, r.Shipping, ref("shipping", sm.ID), KV{"weight", utils.Float(r.WeightKg, 2) + " kg"})

	r.Net = r.Price + r.Packaging + r.Shipping
	r.VAT = r.Net.Bps(e.c.VATBps)
	r.Total = r.Net + r.VAT
	e.add(GroupVAT, "VAT", r.VAT, ref("vat", "standard"), KV{"rate", utils.Percent(e.c.VATBps)}, KV{"on", r.Net.String()})
	return nil
}

func (e *engine) marginBps() (int64, string) {
	m := &e.c.Margin
	if e.spec.MarginOverrideBps != nil {
		return *e.spec.MarginOverrideBps, "manual override"
	}
	var vol rules.VolumeTier
	for _, t := range m.VolumeTiers {
		if e.spec.Books >= t.FromBooks && t.FromBooks >= vol.FromBooks {
			vol = t
		}
	}
	tierID := e.spec.CustomerTier
	if tierID == "" {
		tierID = "standard"
	}
	tier, _ := e.set.CustomerTier(tierID)
	bps := vol.MarginBps
	why := fmt.Sprintf("volume tier %d+ books %s", vol.FromBooks, utils.Percent(vol.MarginBps))
	if tier != nil {
		bps += tier.AdjustBps
		why += fmt.Sprintf(", %s customer %+.2f%%", tier.Name, float64(tier.AdjustBps)/100)
	}
	if e.spec.Rush {
		bps += m.RushAdjustBps
		why += fmt.Sprintf(", rush %+.2f%%", float64(m.RushAdjustBps)/100)
	}
	return bps, why
}

func (e *engine) timeLines(st rules.Step, label, srule string, workerMin, machineMin float64, machineID string, extra ...KV) {
	if workerMin > 0 {
		r := e.rate(st.WorkerRole)
		amt := money.Round(workerMin * float64(r) / 60)
		e.load[rules.WorkerResource(st.WorkerRole)] += workerMin
		e.res.Ops = append(e.res.Ops, Op{st.ID, st.Name, st.Basis, rules.WorkerResource(st.WorkerRole), workerMin})
		e.add(GroupLabour, label, amt, srule, append([]KV{{"minutes", utils.Float(workerMin, 2)}, {"role", st.WorkerRole.String()},
			{"rate incl. on-cost", money.Pence(r).String() + " per hour"}}, extra...)...)
	}
	if machineMin > 0 {
		m, _ := e.set.Machine(machineID)
		amt := money.Round(machineMin * float64(m.PencePerHour) / 60)
		e.load[machineID] += machineMin
		e.res.Ops = append(e.res.Ops, Op{st.ID, st.Name, st.Basis, machineID, machineMin})
		e.add(GroupMachine, label, amt, srule, append([]KV{{"minutes", utils.Float(machineMin, 2)}, {"machine", m.Name},
			{"rate", money.Pence(m.PencePerHour).String() + " per hour"}}, extra...)...)
	}
}

func (e *engine) qty(b rules.Basis) float64 {
	n := float64(len(e.rows))
	books := float64(e.spec.Books)
	switch b {
	case rules.PerJob:
		return 1
	case rules.PerBook:
		return books
	case rules.PerDesign:
		return float64(e.spec.DistinctDesigns())
	case rules.PerSwatch:
		return n * books
	case rules.PerColourway:
		return float64(e.spec.Colourways())
	}
	return 0
}

func (e *engine) rate(role user.WorkerRole) int64 {
	w, _ := e.set.Worker(role)
	return money.Pence(w.PencePerHour).Bps(10000 + e.c.WorkerOncostBps).Int()
}

func (e *engine) nearestDifficulty(score int) string {
	best, bestD := "", math.MaxInt
	for _, d := range e.c.Difficulties {
		diff := d.Score - score
		if diff < 0 {
			diff = -diff
		}
		if diff < bestD {
			best, bestD = d.Label, diff
		}
	}
	return best
}

func (e *engine) areaM2() float64 {
	return float64(e.spec.WidthMM) * float64(e.spec.HeightMM) / 1e6
}

func shippingCost(m *rules.ShippingMethod, kg float64) money.Pence {
	for _, b := range m.Bands {
		if kg <= b.UpToKg {
			return money.Pence(b.Pence)
		}
	}
	last := m.Bands[len(m.Bands)-1]
	over := math.Ceil(kg - last.UpToKg)
	return money.Pence(last.Pence + int64(over)*m.PerKgOverPence)
}

const SetupGroup = "setup"

func (e *engine) setupOps(machine string, minutes float64) {
	add := func(resource string) {
		for i := range e.res.Ops {
			if e.res.Ops[i].Group == SetupGroup && e.res.Ops[i].Resource == resource {
				e.res.Ops[i].Minutes += minutes
				return
			}
		}
		e.res.Ops = append(e.res.Ops, Op{SetupGroup, "Setup and changeovers", rules.PerJob, resource, minutes})
	}
	add(machine)
	add(rules.WorkerResource(e.c.SetupWorkerRole))
}
