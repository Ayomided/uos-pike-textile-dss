package rules

import (
	"adediiji.uk/uos-pike-textile-dss/internal/user"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

type Set struct {
	Constraints Constraints
	Costing     Costing
	Capacity    Capacity
	Calendar    Calendar
	idx         index
}

func (s *Set) Version() string { return s.Costing.Version }

type Constraints struct {
	Version                    string             `json:"version"`
	EffectiveFrom              utils.Date         `json:"effective_from"`
	Description                string             `json:"description"`
	MinSwatchesPerBook         int                `json:"min_swatches_per_book"`
	MaxDistinctSwatchesPerBook int                `json:"max_distinct_swatches_per_book"`
	MaxColourways              int                `json:"max_colourways"`
	MinBooks                   int                `json:"min_books"`
	MaxBooks                   int                `json:"max_books"`
	Defaults                   Defaults           `json:"defaults"`
	ExceptionDetection         ExceptionDetection `json:"exception_detection"`
	SwatchSizeMM               SizeRange          `json:"swatch_size_mm"`
	AllowedBinders             []BinderLimit      `json:"allowed_binders"`
	ForbiddenCombinations      []Combination      `json:"forbidden_combinations"`
}

type SizeRange struct {
	MinWidth  int `json:"min_width"`
	MaxWidth  int `json:"max_width"`
	MinHeight int `json:"min_height"`
	MaxHeight int `json:"max_height"`
}

type BinderLimit struct {
	ID          string `json:"id"`
	MaxSwatches int    `json:"max_swatches"`
}

type Combination struct {
	ID          string `json:"id"`
	FabricClass string `json:"fabric_class,omitempty"`
	Edge        string `json:"edge,omitempty"`
	Binder      string `json:"binder,omitempty"`
	Message     string `json:"message"`
}

type Costing struct {
	Version             string              `json:"version"`
	EffectiveFrom       utils.Date          `json:"effective_from"`
	Description         string              `json:"description"`
	Currency            string              `json:"currency"`
	VATBps              int64               `json:"vat_bps"`
	WorkerOncostBps     int64               `json:"worker_oncost_bps"`
	QuoteValidityDays   int                 `json:"quote_validity_days"`
	SetupWorkerRole     user.WorkerRole     `json:"setup_worker_role"`
	Workers             []Worker            `json:"workers"`
	Machines            []Machine           `json:"machines"`
	Difficulties        []Difficulty        `json:"difficulties"`
	ColourwayComplexity ColourwayComplexity `json:"colourway_complexity"`
	Materials           []Material          `json:"materials"`
	EdgeTreatments      []EdgeTreatment     `json:"edge_treatments"`
	Binders             []Binder            `json:"binders"`
	Steps               []Step              `json:"steps"`
	MaterialPriceBreaks []PriceBreak        `json:"material_price_breaks"`
	Margin              Margin              `json:"margin"`
	Packaging           Packaging           `json:"packaging"`
	Shipping            []ShippingMethod    `json:"shipping"`
}

type Worker struct {
	ID           user.WorkerRole `json:"id"`
	Name         string          `json:"name"`
	PencePerHour int64           `json:"pence_per_hour"`
}

type Machine struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	PencePerHour int64   `json:"pence_per_hour"`
	SetupMinutes float64 `json:"setup_minutes"`
}

type Difficulty struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	ComplexityBps int64  `json:"complexity_bps"`
	Score         int    `json:"score"`
}

type ColourwayComplexity struct {
	FreeColourways int   `json:"free_colourways"`
	BpsPerExtra    int64 `json:"bps_per_extra"`
}

type Material struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	FabricClass    string `json:"fabric_class"`
	CostPencePerM2 int64  `json:"cost_pence_per_m2"`
	WastageBps     int64  `json:"wastage_bps"`
	Difficulty     string `json:"difficulty"`
	GSM            int    `json:"gsm"`
}

type EdgeTreatment struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	EquivalenceGroup    string  `json:"equivalence_group"`
	WorkerMinPerSwatch  float64 `json:"worker_min_per_swatch"`
	MachineMinPerSwatch float64 `json:"machine_min_per_swatch"`
	MachineID           string  `json:"machine_id"`
	ComplexityBps       int64   `json:"complexity_bps"`
	ChangeoverMinutes   float64 `json:"changeover_minutes"`
}

type Binder struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	EquivalenceGroup string `json:"equivalence_group"`
	CostPence        int64  `json:"cost_pence"`
	WeightGrams      int    `json:"weight_grams"`
}

type Basis string

const (
	PerJob       Basis = "per_job"
	PerBook      Basis = "per_book"
	PerDesign    Basis = "per_design"
	PerSwatch    Basis = "per_swatch"
	PerColourway Basis = "per_colourway"
)

type Step struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Basis      Basis           `json:"basis"`
	FromEdge   bool            `json:"from_edge,omitempty"`
	WorkerRole user.WorkerRole `json:"worker_role"`
	WorkerMin  float64         `json:"worker_min"`
	MachineMin float64         `json:"machine_min"`
	MachineID  string          `json:"machine_id"`
}

type PriceBreak struct {
	FromM2      float64 `json:"from_m2"`
	DiscountBps int64   `json:"discount_bps"`
}

type Margin struct {
	FloorBps           int64          `json:"floor_bps"`
	RushAdjustBps      int64          `json:"rush_adjust_bps"`
	RushWithinWorkDays int            `json:"rush_within_working_days"`
	VolumeTiers        []VolumeTier   `json:"volume_tiers"`
	CustomerTiers      []CustomerTier `json:"customer_tiers"`
}

type VolumeTier struct {
	FromBooks int   `json:"from_books"`
	MarginBps int64 `json:"margin_bps"`
}

type CustomerTier struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AdjustBps int64  `json:"adjust_bps"`
}

type Packaging struct {
	PencePerBook       int64 `json:"pence_per_book"`
	WeightGramsPerBook int   `json:"weight_grams_per_book"`
}

type ShippingMethod struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	TransitWorkingDays int            `json:"transit_working_days"`
	PerKgOverPence     int64          `json:"per_kg_over_pence"`
	Bands              []ShippingBand `json:"bands"`
}

type ShippingBand struct {
	UpToKg float64 `json:"up_to_kg"`
	Pence  int64   `json:"pence"`
}

type Capacity struct {
	Version                string            `json:"version"`
	EffectiveFrom          utils.Date        `json:"effective_from"`
	Description            string            `json:"description"`
	PlanningUtilisationBps int64             `json:"planning_utilisation_bps"`
	OvertimeBps            int64             `json:"overtime_bps"`
	OvertimePremiumBps     int64             `json:"overtime_premium_bps"`
	PlanningHorizonDays    int               `json:"planning_horizon_days"`
	CheapestSlackDays      int               `json:"cheapest_slack_days"`
	Shifts                 []Shift           `json:"shifts"`
	Machines               []MachineCapacity `json:"machines"`
	Workers                []WorkerCapacity  `json:"workers"`
	Booked                 []Booked          `json:"booked"`
}

type Shift struct {
	ID           string   `json:"id"`
	Days         []string `json:"days"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	BreakMinutes int      `json:"break_minutes"`
}

type MachineCapacity struct {
	ID      string `json:"id"`
	Count   int    `json:"count"`
	ShiftID string `json:"shift_id"`
}

type WorkerCapacity struct {
	ID      user.WorkerRole `json:"id"`
	Count   int             `json:"count"`
	ShiftID string          `json:"shift_id"`
}

type Booked struct {
	Date     utils.Date `json:"date"`
	Resource string     `json:"resource"`
	Minutes  float64    `json:"minutes"`
}

type Calendar struct {
	Version       string     `json:"version"`
	EffectiveFrom utils.Date `json:"effective_from"`
	Description   string     `json:"description"`
	WorkingDays   []string   `json:"working_days"`
	Closures      []Closure  `json:"closures"`
}

type Closure struct {
	Date utils.Date `json:"date"`
	Name string     `json:"name"`
}

type Defaults struct {
	WidthMM  int `json:"width_mm"`
	HeightMM int `json:"height_mm"`
	Books    int `json:"books"`
}

type ExceptionDetection struct {
	SwatchTolerancePct int     `json:"swatch_tolerance_pct"`
	BooksFactor        float64 `json:"books_factor"`
	MinSimilar         int     `json:"min_similar"`
	Threshold          float64 `json:"threshold"`
}

func WorkerResource(role user.WorkerRole) string { return "worker:" + role.String() }
