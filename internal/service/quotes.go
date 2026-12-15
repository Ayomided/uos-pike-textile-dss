package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/catalogue"
	"adediiji.uk/uos-pike-textile-dss/internal/check"
	"adediiji.uk/uos-pike-textile-dss/internal/optimiser"
	"adediiji.uk/uos-pike-textile-dss/internal/pricing"
	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/suggest"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

type Option struct {
	// Exceptions *exceptions.Report
	Spec   quote.Spec
	Result *pricing.Result
	Plan   catalogue.Plan
	Title  string

	// Explanation and Saving are set on the suggested option only.
	Explanation   []string
	Saving        int64
	DeliveryShift int
}

type EvalOptions struct {
	Suggestions bool
	Optimise    bool
	Mode        string
}

func DefaultMode(expected time.Time) string {
	if expected.IsZero() {
		return optimiser.Earliest
	}
	return optimiser.Cheapest
}

func ValidMode(m string) bool { return m == optimiser.Earliest || m == optimiser.Cheapest }

type Evaluation struct {
	Env   *Env
	Check check.Result
	Yours *Option
	Best  *Option
	Alts  []suggest.Alternative
	Rush  bool
	Mode  string

	// ExpectedOK is true when the estimate meets the expected date.
	ExpectedOK bool
	Err        error
}

func (s *Service) evaluator(env *Env, rush bool) suggest.Evaluator {
	return func(sp quote.Spec) (*pricing.Result, catalogue.Plan, check.Result, error) {
		sp.Rush = rush
		chk := check.Spec(env.Set, s.Colours, sp)
		if !chk.OK() {
			return nil, catalogue.Plan{}, chk, nil
		}
		res, err := pricing.Price(env.Set, sp)
		if err != nil {
			return nil, catalogue.Plan{}, chk, err
		}
		sm, _ := env.Set.ShippingMethod(sp.ShippingMethodID)
		from := s.Today().AddDate(0, 0, 1)
		plan, err := catalogue.Estimate(env.Set, env.Cal, res.Load, from, sm.TransitWorkingDays)
		return res, plan, chk, err
	}
}

func (s *Service) IsRush(env *Env, expected time.Time) bool {
	if expected.IsZero() {
		return false
	}
	return env.Cal.WorkingDaysBetween(s.Today(), expected) <= env.Set.Costing.Margin.RushWithinWorkDays
}

func (s *Service) Evaluate(ctx context.Context, q *quote.Quote, o EvalOptions) (*Evaluation, error) {
	env, err := s.Env(ctx, q.RuleVersion)
	if err != nil {
		return nil, err
	}
	if !ValidMode(o.Mode) {
		o.Mode = DefaultMode(q.ExpectedDate)
	}
	ev := &Evaluation{Env: env, Rush: s.IsRush(env, q.ExpectedDate), Mode: o.Mode}
	eval := s.evaluator(env, ev.Rush)
	res, quick, chk, err := eval(q.Spec)
	ev.Check = chk
	if err != nil {
		ev.Err = err
		return ev, nil
	}
	if res == nil {
		return ev, nil
	}
	sp := q.Spec
	sp.Rush = ev.Rush
	plan := quick
	if o.Optimise {
		plan = s.optimisedPlan(ctx, env, res, sp, q.ExpectedDate, o.Mode, quick)
	}
	ev.Yours = &Option{Spec: sp, Result: res, Plan: plan, Title: "Your configuration"}
	ev.ExpectedOK = q.ExpectedDate.IsZero() || !plan.Delivery.After(q.ExpectedDate)
	if o.Suggestions {
		// Alternatives are compared with the quick check so that every one is
		// planned the same way. The winner is then planned properly.
		ev.Alts = suggest.Find(env.Set, eval, sp, res, quick)
		if b := suggest.Best(ev.Alts); b != nil {
			alt := *b
			alt.Spec.Rush = ev.Rush
			if o.Optimise {
				p := s.optimisedPlan(ctx, env, alt.Result, alt.Spec, q.ExpectedDate, o.Mode, alt.Plan)
				suggest.Refresh(&alt, res, plan, p)
			}
			ev.Best = &Option{Spec: alt.Spec, Result: alt.Result, Plan: alt.Plan, Title: alt.Title,
				Explanation: alt.Explanation, Saving: alt.Saving.Int(), DeliveryShift: alt.DeliveryShift}
		}
	}
	return ev, nil
}

// optimisedPlan asks the optimiser for a plan. If there is no optimiser, or it
// fails, the quick plan is returned, marked with the reason so the screens can
// say the date did not come from the optimiser.
func (s *Service) optimisedPlan(ctx context.Context, env *Env, res *pricing.Result, sp quote.Spec, expected time.Time, mode string, quick catalogue.Plan) catalogue.Plan {
	if s.Optimiser == nil {
		return quick
	}
	sm, ok := env.Set.ShippingMethod(sp.ShippingMethodID)
	if !ok {
		return quick
	}
	req, err := optimiser.BuildRequest(env.Set, env.Cal, res, optimiser.Params{
		Mode: mode, From: s.Today().AddDate(0, 0, 1), Expected: expected, TransitDays: sm.TransitWorkingDays})
	if err != nil {
		return s.fellBack(quick, err)
	}
	ctx, cancel := context.WithTimeout(ctx, optimiser.SolverTimeout+2*time.Second)
	defer cancel()
	resp, err := s.Optimiser.Solve(ctx, req)
	if err != nil {
		return s.fellBack(quick, err)
	}
	plan, err := resp.Plan(req, env.Cal, sm.TransitWorkingDays)
	if err != nil {
		return s.fellBack(quick, err)
	}
	return plan
}

// fellBack logs why the optimiser was not used and flags the quick plan. The
// detail stays in the log: it can name internal addresses.
func (s *Service) fellBack(quick catalogue.Plan, err error) catalogue.Plan {
	s.Log.Warn("optimiser not used, falling back to the capacity check", "err", err)
	quick.Fallback = plainReason(err)
	return quick
}

func plainReason(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "unreachable"), strings.Contains(msg, "deadline exceeded"), strings.Contains(msg, "Client.Timeout"):
		return "the optimiser did not answer in time"
	case strings.Contains(msg, "found no schedule"):
		return "the optimiser found no schedule inside the planning horizon"
	default:
		return "the optimiser gave an unusable answer"
	}
}

// QuoteRef builds the reference from the sequence, designer and month.
func QuoteRef(seq, designerID int64, now time.Time) string {
	return fmt.Sprintf("PKT-%03d-%02d-%s", seq, designerID, now.Format("200601"))
}

// NewDraft creates an empty draft pinned to the rule set in force.
func (s *Service) NewDraft(ctx context.Context, u *user.User) (*quote.Quote, error) {
	if u == nil || u.Role != user.RoleDesigner {
		return nil, ErrForbidden
	}
	env, err := s.ActiveEnv(ctx)
	if err != nil {
		return nil, err
	}
	c := &env.Set.Constraints
	sp := quote.Spec{
		WidthMM: c.Defaults.WidthMM, HeightMM: c.Defaults.HeightMM, Books: c.Defaults.Books,
		CustomerTier: "standard", Swatches: []quote.Swatch{{}},
	}
	if len(c.AllowedBinders) > 0 {
		sp.BinderID = c.AllowedBinders[0].ID
	}
	if len(env.Set.Costing.Shipping) > 0 {
		sp.ShippingMethodID = env.Set.Costing.Shipping[0].ID
	}
	now := s.Now()
	q := &quote.Quote{Status: quote.Draft, DesignerID: u.ID, DesignerName: u.Name, Spec: sp,
		RuleVersion: env.Set.Version(), CreatedAt: now, UpdatedAt: now}
	if err := s.Store.InsertQuote(ctx, q, func(seq int64) string { return QuoteRef(seq, u.ID, now) }); err != nil {
		return nil, err
	}
	// _ = s.Store.AddAudit(ctx, now, u.Name, "quote.create", q.Ref, "new draft on rule set "+q.RuleVersion)
	return q, nil
}

// Get loads a quote and lapses it to expired if its validity has passed.
func (s *Service) Get(ctx context.Context, id int64) (*quote.Quote, error) {
	q, err := s.Store.Quote(ctx, id)
	if err != nil {
		return nil, err
	}
	if quote.EffectiveStatus(q.Status, q.ValidUntil, s.Now()) == quote.Expired && q.Status == quote.Issued {
		q.Status = quote.Expired
		q.UpdatedAt = s.Now()
		if err := s.Store.UpdateQuote(ctx, q); err != nil {
			return nil, err
		}
	}
	return q, nil
}

func canEdit(u *user.User, q *quote.Quote) bool {
	return u != nil && u.Role == user.RoleDesigner && q.Status == quote.Draft
}

// Save stores edits to a draft. Changing the configuration or the date clears
// any selection and approval, because they applied to the old numbers.
func (s *Service) Save(ctx context.Context, u *user.User, q *quote.Quote) error {
	if !canEdit(u, q) {
		return fmt.Errorf("%w: only a designer can edit a draft", ErrForbidden)
	}
	old, err := s.Store.Quote(ctx, q.ID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(old.Spec, q.Spec) || !old.ExpectedDate.Equal(q.ExpectedDate) {
		q.Selected, q.ApprovedBy, q.ApprovedAt = "", "", time.Time{}
	}
	q.EstimatedDate = time.Time{}
	if ev, err := s.Evaluate(ctx, q, EvalOptions{}); err == nil && ev.Yours != nil {
		q.EstimatedDate = ev.Yours.Plan.Delivery
	}
	q.UpdatedAt = s.Now()
	return s.Store.UpdateQuote(ctx, q)
}

// Calculate saves a draft and then plans it with the optimiser, so the
// estimated delivery date is the optimiser's and not the quick estimate.
func (s *Service) Calculate(ctx context.Context, u *user.User, q *quote.Quote) error {
	if err := s.Save(ctx, u, q); err != nil {
		return err
	}
	ev, err := s.Evaluate(ctx, q, EvalOptions{Optimise: true})
	if err != nil || ev.Yours == nil {
		return err
	}
	if q.EstimatedDate.Equal(ev.Yours.Plan.Delivery) {
		return nil
	}
	q.EstimatedDate, q.UpdatedAt = ev.Yours.Plan.Delivery, s.Now()
	return s.Store.UpdateQuote(ctx, q)
}

// Select records which card the designer chose, or clears it.
func (s *Service) Select(ctx context.Context, u *user.User, q *quote.Quote, option string) error {
	if !canEdit(u, q) {
		return ErrForbidden
	}
	switch option {
	case quote.OptionNone, quote.OptionYours, quote.OptionSuggested:
	default:
		return fmt.Errorf("service: unknown option %q", option)
	}
	if option != q.Selected {
		q.ApprovedBy, q.ApprovedAt = "", time.Time{}
	}
	q.Selected = option
	q.UpdatedAt = s.Now()
	return s.Store.UpdateQuote(ctx, q)
}

func (s *Service) chosen(ctx context.Context, q *quote.Quote, mode string, optimise bool) (*Evaluation, *Option, error) {
	ev, err := s.Evaluate(ctx, q, EvalOptions{Suggestions: q.Selected == quote.OptionSuggested, Optimise: optimise, Mode: mode})
	if err != nil {
		return nil, nil, err
	}
	if ev.Err != nil {
		return nil, nil, ev.Err
	}
	if ev.Yours == nil {
		return ev, nil, ErrInvalid
	}
	switch q.Selected {
	case quote.OptionYours:
		return ev, ev.Yours, nil
	case quote.OptionSuggested:
		if ev.Best == nil {
			return ev, nil, fmt.Errorf("%w: there is no suggestion any more", ErrState)
		}
		return ev, ev.Best, nil
	}
	return ev, nil, ErrNothingSelected
}

// Approve records a manager's approval of a below-floor margin.
func (s *Service) Approve(ctx context.Context, u *user.User, q *quote.Quote) error {
	if u == nil || u.Role != user.RoleManager {
		return ErrForbidden
	}
	if q.Status != quote.Draft {
		return ErrState
	}
	_, opt, err := s.chosen(ctx, q, "", false)
	if err != nil {
		return err
	}
	if !opt.Result.RequiresApproval {
		return fmt.Errorf("%w: the margin is above the floor", ErrState)
	}
	q.ApprovedBy, q.ApprovedAt, q.UpdatedAt = u.Name, s.Now(), s.Now()
	if err := s.Store.UpdateQuote(ctx, q); err != nil {
		return err
	}
	return nil
	// return s.Store.AddAudit(ctx, s.Now(), u.Name, "quote.approve", q.Ref, opt.Result.ApprovalReason)
}

// Issue freezes the selected option as the proposed quote. The inputs, the
// priced result and the rule-set version are stored so it can be reproduced.
func (s *Service) Issue(ctx context.Context, u *user.User, q *quote.Quote, mode string) error {
	if !canEdit(u, q) {
		return ErrForbidden
	}
	ev, opt, err := s.chosen(ctx, q, mode, true)
	if err != nil {
		return err
	}
	if opt.Result.RequiresApproval && q.ApprovedBy == "" {
		return ErrApprovalRequired
	}
	body, err := json.Marshal(opt.Result)
	if err != nil {
		return err
	}
	now := s.Now()
	spec := opt.Spec
	q.IssuedSpec = &spec
	q.IssuedResult = body
	q.BaseCost, q.Total = opt.Result.BaseCost.Int(), opt.Result.Total.Int()
	q.EstimatedDate = opt.Plan.Delivery
	q.IssuedAt = now
	q.ValidUntil = s.Today().AddDate(0, 0, ev.Env.Set.Costing.QuoteValidityDays)
	q.Status, q.UpdatedAt = quote.Issued, now
	if err := s.Store.UpdateQuote(ctx, q); err != nil {
		return err
	}
	return nil
	// return s.Store.AddAudit(ctx, now, u.Name, "quote.issue", q.Ref, fmt.Sprintf("rule set %s, option %s, total %s, delivery %s planned by %s, %s", q.RuleVersion, q.Selected, opt.Result.Total, opt.Plan.Delivery.Format("2006-01-02"), opt.Plan.Source, exceptionNote(opt.Exceptions)))
}

// Respond records the customer's answer to an issued quote.
func (s *Service) Respond(ctx context.Context, u *user.User, q *quote.Quote, accept bool) error {
	if u == nil || u.Role != user.RoleDesigner {
		return ErrForbidden
	}
	if q.Status != quote.Issued {
		return fmt.Errorf("%w: quote is %s", ErrState, q.Status)
	}
	q.Status = quote.Rejected
	action := "quote.reject"
	if accept {
		q.Status, action = quote.Accepted, "quote.accept"
	}
	q.UpdatedAt = s.Now()
	if err := s.Store.UpdateQuote(ctx, q); err != nil {
		return err
	}
	_ = action
	return nil
	// return s.Store.AddAudit(ctx, s.Now(), u.Name, action, q.Ref, "")
}

// Revise starts a new draft revision from a quote that is no longer open,
// pinned to the rule set now in force. The old revision is kept.
func (s *Service) Revise(ctx context.Context, u *user.User, q *quote.Quote) (*quote.Quote, error) {
	if u == nil || u.Role != user.RoleDesigner {
		return nil, ErrForbidden
	}
	if q.Status == quote.Draft || q.SupersededBy != 0 {
		return nil, fmt.Errorf("%w: quote is %s", ErrState, q.Status)
	}
	env, err := s.ActiveEnv(ctx)
	if err != nil {
		return nil, err
	}
	spec := q.Spec
	if q.IssuedSpec != nil {
		spec = *q.IssuedSpec
	}
	spec.Swatches = append([]quote.Swatch(nil), spec.Swatches...)
	spec.Rush = false
	now := s.Now()
	n := &quote.Quote{Seq: q.Seq, Revision: q.Revision + 1, Status: quote.Draft,
		Client: q.Client, Contact: q.Contact, ContactAddress: q.ContactAddress, DeliveryAddress: q.DeliveryAddress, Notes: q.Notes,
		DesignerID: u.ID, DesignerName: u.Name, ExpectedDate: q.ExpectedDate, Spec: spec,
		RuleVersion: env.Set.Version(), CreatedAt: now, UpdatedAt: now}
	if err := s.Store.InsertQuote(ctx, n, func(int64) string { return q.Ref }); err != nil {
		return nil, err
	}
	q.SupersededBy, q.UpdatedAt = n.ID, now
	if err := s.Store.UpdateQuote(ctx, q); err != nil {
		return nil, err
	}
	// _ = s.Store.AddAudit(ctx, now, u.Name, "quote.revise", n.DisplayRef(), "revised from revision "+fmt.Sprint(q.Revision))
	return n, nil
}
