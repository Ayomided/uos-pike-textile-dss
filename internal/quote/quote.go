package quote

import (
	"encoding/json/jsontext"
	"strconv"
	"time"
)

type Status string

const (
	Draft    Status = "draft"
	Issued   Status = "issued"
	Accepted Status = "accepted"
	Rejected Status = "rejected"
	Expired  Status = "expired"
)

// Selected card on the comparison screen.
const (
	OptionNone      = ""
	OptionYours     = "yours"
	OptionSuggested = "suggested"
)

type Quote struct {
	ID       int64
	Seq      int64
	Revision int
	Ref      string
	Status   Status

	// Job fields
	Client          string
	Contact         string
	ContactAddress  string
	DeliveryAddress string
	Notes           string
	DesignerID      int64
	DesignerName    string

	ExpectedDate  time.Time
	EstimatedDate time.Time

	// Constraint and suggestion fields
	Spec        Spec
	RuleVersion string
	Selected    string

	ApprovedBy string
	ApprovedAt time.Time

	// Issuance fields
	IssuedAt     time.Time
	ValidUntil   time.Time
	IssuedSpec   *Spec
	IssuedResult jsontext.Value
	BaseCost     int64
	Total        int64

	SupersededBy int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Summary struct {
	ID           int64
	Ref          string
	Revision     int
	Status       Status
	Client       string
	DesignerName string
	ExpectedDate time.Time
	BaseCost     int64
	Total        int64
	ValidUntil   time.Time
	SupersededBy int64
	UpdatedAt    time.Time
}

func EffectiveStatus(st Status, validUntil, now time.Time) Status {
	if st == Issued && !validUntil.IsZero() && now.After(validUntil) {
		return Expired
	}
	return st
}

func (q *Quote) DisplayRef() string {
	if q.Revision > 1 {
		return q.Ref + " r" + strconv.Itoa(q.Revision)
	}
	return q.Ref
}
