package quote

type Swatch struct {
	MaterialID string `json:"material_id"`
	ColourID   string `json:"colour_id"`
	EdgeID     string `json:"edge_id"`
}

type Spec struct {
	WidthMM           int      `json:"width_mm"`
	HeightMM          int      `json:"height_mm"`
	Books             int      `json:"books"`
	BinderID          string   `json:"binder_id"`
	ShippingMethodID  string   `json:"shipping_method_id"`
	CustomerTier      string   `json:"customer_tier"`
	Rush              bool     `json:"rush"`
	MarginOverrideBps *int64   `json:"margin_override_bps,omitempty"`
	Swatches          []Swatch `json:"swatches"`
}

func (s Spec) Colourways() int {
	seen := map[string]struct{}{}
	for _, sw := range s.Swatches {
		seen[sw.ColourID] = struct{}{}
	}
	return len(seen)
}

func (s Spec) DistinctDesigns() int {
	seen := map[Swatch]struct{}{}
	for _, sw := range s.Swatches {
		seen[sw] = struct{}{}
	}
	return len(seen)
}
