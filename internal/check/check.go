package check

import (
	"fmt"
	"strings"

	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
)

const (
	RuleBooks       = "CON-BOOKS"
	RuleSize        = "CON-SWATCH-SIZE"
	RuleMinSwatches = "CON-MIN-SWATCHES"
	RuleMaxSwatches = "CON-MAX-SWATCHES"
	RuleColourways  = "CON-MAX-COLOURWAYS"
	RuleBinder      = "CON-BINDER"
	RuleReference   = "CON-REFERENCE"
	RuleDuplicate   = "CON-DUPLICATE"
)

type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

type Violation struct {
	Field    string
	Rule     string
	Severity Severity
	Message  string
}

type Colours interface{ Has(id string) bool }

type Result struct {
	Violations     []Violation
	Swatches       int
	SwatchLimit    int
	Colourways     int
	ColourwayLimit int
}

func (r Result) OK() bool {
	for _, v := range r.Violations {
		if v.Severity == Error {
			return false
		}
	}
	return true
}

func (r Result) ForField(field string) []Violation {
	var out []Violation
	for _, v := range r.Violations {
		if v.Field == field {
			out = append(out, v)
		}
	}
	return out
}

func Spec(set *rules.Set, cat Colours, sp quote.Spec) Result {
	c := &set.Constraints
	res := Result{Swatches: sp.DistinctDesigns(), Colourways: sp.Colourways(), SwatchLimit: c.MaxDistinctSwatchesPerBook, ColourwayLimit: c.MaxColourways}
	add := func(field, rule string, sev Severity, format string, args ...any) {
		res.Violations = append(res.Violations, Violation{field, rule, sev, fmt.Sprintf(format, args...) + " (rule " + rule + ")"})
	}

	if sp.Books < c.MinBooks || sp.Books > c.MaxBooks {
		add("books", RuleBooks, Error, "The number of sample books must be between %d and %d, not %d", c.MinBooks, c.MaxBooks, sp.Books)
	}
	z := c.SwatchSizeMM
	if sp.WidthMM < z.MinWidth || sp.WidthMM > z.MaxWidth || sp.HeightMM < z.MinHeight || sp.HeightMM > z.MaxHeight {
		add("swatch_size", RuleSize, Error, "Swatches must be %d to %d mm wide and %d to %d mm high, not %d by %d mm", z.MinWidth, z.MaxWidth, z.MinHeight, z.MaxHeight, sp.WidthMM, sp.HeightMM)
	}

	binderOK := false
	if lim, ok := set.BinderLimit(sp.BinderID); ok {
		binderOK = true
		if lim.MaxSwatches < res.SwatchLimit {
			res.SwatchLimit = lim.MaxSwatches
		}
	} else {
		add("binder", RuleBinder, Error, "Choose a binder from the allowed list")
	}
	if _, ok := set.ShippingMethod(sp.ShippingMethodID); !ok {
		add("shipping_method", RuleReference, Error, "Choose a delivery method")
	}
	if sp.CustomerTier != "" {
		if _, ok := set.CustomerTier(sp.CustomerTier); !ok {
			add("customer_tier", RuleReference, Error, "Unknown customer tier %q", sp.CustomerTier)
		}
	}

	if res.Swatches < c.MinSwatchesPerBook {
		add("swatches", RuleMinSwatches, Error, "A sample book needs at least %d swatches; this one has %d", c.MinSwatchesPerBook, res.Swatches)
	}
	if res.Swatches > res.SwatchLimit {
		if binderOK && res.SwatchLimit < c.MaxDistinctSwatchesPerBook {
			add("swatches", RuleMaxSwatches, Error, "The %s holds at most %d swatches; this book has %d. Remove %d or choose a larger binder", binderName(set, sp.BinderID), res.SwatchLimit, res.Swatches, res.Swatches-res.SwatchLimit)
		} else {
			add("swatches", RuleMaxSwatches, Error, "A sample book can hold at most %d distinct swatches; this one has %d. Remove %d", res.SwatchLimit, res.Swatches, res.Swatches-res.SwatchLimit)
		}
	}
	if res.Colourways > c.MaxColourways {
		add("swatches", RuleColourways, Error, "A job can use at most %d colourways; this one has %d", c.MaxColourways, res.Colourways)
	}

	seen := map[quote.Swatch]int{}
	for i, sw := range sp.Swatches {
		n := i + 1
		field := fmt.Sprintf("swatch.%d", n)
		mat, mok := set.Material(sw.MaterialID)
		if !mok {
			add(field+".material", RuleReference, Error, "Swatch %d needs a fabric type", n)
		}
		if _, eok := set.Edge(sw.EdgeID); !eok {
			add(field+".edge", RuleReference, Error, "Swatch %d needs an edge treatment", n)
		}
		if !cat.Has(sw.ColourID) {
			add(field+".colour", RuleReference, Error, "Swatch %d needs a colour from the catalogue", n)
		}
		if first, dup := seen[sw]; dup {
			add(field, RuleDuplicate, Warning, "Swatch %d repeats swatch %d. It counts once towards the limit", n, first)
		} else {
			seen[sw] = n
		}
		if mok {
			if fc := rules.Forbidden(set, mat.FabricClass, sw.EdgeID, ""); fc != nil && sw.EdgeID != "" {
				add(field+".edge", fc.ID, Error, "Swatch %d: %s cannot use this edge treatment. %s", n, mat.Name, fc.Message)
			}
			if binderOK {
				if fc := rules.Forbidden(set, mat.FabricClass, "", sp.BinderID); fc != nil && fc.Binder != "" {
					add("binder", fc.ID, Error, "Swatch %d: %s cannot go in the %s. %s", n, mat.Name, binderName(set, sp.BinderID), fc.Message)
				}
			}
		}
	}
	return res
}

func binderName(set *rules.Set, id string) string {
	if b, ok := set.Binder(id); ok {
		return strings.ToLower(b.Name)
	}
	return id
}
