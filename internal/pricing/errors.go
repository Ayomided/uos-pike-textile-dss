package pricing

import "errors"

var (
	ErrNoNegativeBooks      = errors.New("pricing: books must be at least 1")
	ErrAtleatOneSwatch      = errors.New("pricing: no swatches")
	ErrNoNegativeSwatchSize = errors.New("pricing: swatch size must be positive")
)
