package rules

import "adediiji.uk/uos-pike-textile-dss/internal/user"

type index struct {
	workers      map[string]*Worker
	machines     map[string]*Machine
	difficulties map[string]*Difficulty
	materials    map[string]*Material
	edges        map[string]*EdgeTreatment
	binders      map[string]*Binder
	binderLimits map[string]*BinderLimit
	shipping     map[string]*ShippingMethod
	tiers        map[string]*CustomerTier
}

func mapBy[T any](items []T, id func(*T) string) map[string]*T {
	m := make(map[string]*T, len(items))
	for i := range items {
		m[id(&items[i])] = &items[i]
	}
	return m
}

func (s *Set) Reindex() {
	c := &s.Costing
	s.idx = index{
		workers:      mapBy(c.Workers, func(x *Worker) string { return x.ID.String() }),
		machines:     mapBy(c.Machines, func(x *Machine) string { return x.ID }),
		difficulties: mapBy(c.Difficulties, func(x *Difficulty) string { return x.ID }),
		materials:    mapBy(c.Materials, func(x *Material) string { return x.ID }),
		edges:        mapBy(c.EdgeTreatments, func(x *EdgeTreatment) string { return x.ID }),
		binders:      mapBy(c.Binders, func(x *Binder) string { return x.ID }),
		binderLimits: mapBy(s.Constraints.AllowedBinders, func(x *BinderLimit) string { return x.ID }),
		shipping:     mapBy(c.Shipping, func(x *ShippingMethod) string { return x.ID }),
		tiers:        mapBy(c.Margin.CustomerTiers, func(x *CustomerTier) string { return x.ID }),
	}
}

func (s *Set) Worker(id user.WorkerRole) (*Worker, bool) {
	v, ok := s.idx.workers[id.String()]
	return v, ok
}
func (s *Set) Machine(id string) (*Machine, bool) { v, ok := s.idx.machines[id]; return v, ok }
func (s *Set) Difficulty(id string) (*Difficulty, bool) {
	v, ok := s.idx.difficulties[id]
	return v, ok
}
func (s *Set) Material(id string) (*Material, bool)  { v, ok := s.idx.materials[id]; return v, ok }
func (s *Set) Edge(id string) (*EdgeTreatment, bool) { v, ok := s.idx.edges[id]; return v, ok }
func (s *Set) Binder(id string) (*Binder, bool)      { v, ok := s.idx.binders[id]; return v, ok }
func (s *Set) BinderLimit(id string) (*BinderLimit, bool) {
	v, ok := s.idx.binderLimits[id]
	return v, ok
}
func (s *Set) ShippingMethod(id string) (*ShippingMethod, bool) {
	v, ok := s.idx.shipping[id]
	return v, ok
}
func (s *Set) CustomerTier(id string) (*CustomerTier, bool) { v, ok := s.idx.tiers[id]; return v, ok }
