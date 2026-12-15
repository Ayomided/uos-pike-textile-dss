package pricing

import (
	"adediiji.uk/uos-pike-textile-dss/internal/money"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
)

type Group string

const (
	GroupMaterial   Group = "material"
	GroupLabour     Group = "labour"
	GroupMachine    Group = "machine"
	GroupSetup      Group = "setup"
	GroupComplexity Group = "complexity"
	GroupMargin     Group = "margin"
	GroupPackaging  Group = "packaging"
	GroupShipping   Group = "shipping"
	GroupVAT        Group = "vat"
)

// Groups that sum up to the base cost
var BaseGroups = []Group{GroupMaterial, GroupLabour, GroupMachine, GroupSetup, GroupComplexity}

type KV struct{ Key, Value string }

type Line struct {
	Group       Group
	Description string
	Amount      money.Pence
	Rule        string
	Inputs      []KV
}

// The minutes the job needs from one resource
type ResourceLoad struct {
	Resource string
	Minutes  float64
}

// A requirement from a resource for a step
type Op struct {
	Group    string
	Name     string
	Basis    rules.Basis
	Resource string
	Minutes  float64
}

// A complete pricing outcome.
type Result struct {
	RuleSetVersion string
	Lines          []Line

	Swatches   int
	Colourways int
	Books      int

	ComplexityBps   int64
	DifficultyLabel string
	DifficultyScore int

	// BaseCost is the sum of the base groups. It excludes margin, shipping and VAT.
	BaseCost     money.Pence
	SetupPerBook money.Pence

	MarginBps        int64
	MarginAmount     money.Pence
	Price            money.Pence // base cost plus margin
	Packaging        money.Pence
	Shipping         money.Pence
	WeightKg         float64
	Net              money.Pence // price plus packaging and shipping
	VAT              money.Pence
	Total            money.Pence
	RequiresApproval bool
	ApprovalReason   string

	Load []ResourceLoad
	Ops  []Op
}

func (r *Result) Subtotal(g Group) money.Pence {
	var total money.Pence
	for _, line := range r.Lines {
		if line.Group == g {
			total += line.Amount
		}
	}
	return total
}

func (r *Result) LinesFor(g Group) []Line {
	var out []Line
	for _, line := range r.Lines {
		if line.Group == g {
			out = append(out, line)
		}
	}
	return out
}

func (r *Result) LoadFor(resource string) float64 {
	for _, load := range r.Load {
		if load.Resource == resource {
			return load.Minutes
		}
	}
	return 0
}
