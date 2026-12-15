package web

type pick struct {
	Card        cardView
	QuoteID     int64
	CanSelect   bool
	Breakdown   bool
	Suggestions bool
	Mode        string
}
