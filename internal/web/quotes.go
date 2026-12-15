package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"adediiji.uk/uos-pike-textile-dss/internal/pricing"
	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/service"
	"adediiji.uk/uos-pike-textile-dss/internal/store"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

func (s *Server) loadQuote(w http.ResponseWriter, r *http.Request) (*quote.Quote, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.fail(w, r, http.StatusNotFound, "No such quote.")
		return nil, false
	}
	q, err := s.svc.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, http.StatusNotFound, "No such quote.")
		} else {
			s.log.Error("load quote", "id", id, "err", err)
			s.fail(w, r, http.StatusInternalServerError, "Could not load the quote.")
		}
		return nil, false
	}
	return q, true
}

// serviceError turns a service error into the right status and message.
func (s *Server) serviceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, service.ErrForbidden):
		s.fail(w, r, http.StatusForbidden, "Your role cannot do that.")
	case errors.Is(err, service.ErrState), errors.Is(err, service.ErrNothingSelected), errors.Is(err, service.ErrApprovalRequired), errors.Is(err, service.ErrInvalid):
		s.fail(w, r, http.StatusConflict, strings.TrimPrefix(err.Error(), "service: "))
	case errors.Is(err, store.ErrNotFound):
		s.fail(w, r, http.StatusNotFound, "Not found.")
	default:
		s.log.Error("service", "err", err)
		s.fail(w, r, http.StatusInternalServerError, "Something went wrong. It has been logged.")
	}
}

type listView struct {
	Rows     []quote.Summary
	Text     string
	Status   string
	Statuses []quote.Status
	CanNew   bool
}

func (s *Server) quoteList(w http.ResponseWriter, r *http.Request, u *user.User) {
	f := store.QuoteFilter{Text: strings.TrimSpace(r.URL.Query().Get("q")), Status: r.URL.Query().Get("status")}
	rows, err := s.svc.Store.ListQuotes(r.Context(), f)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	now := s.svc.Now()
	for i := range rows {
		rows[i].Status = quote.EffectiveStatus(rows[i].Status, rows[i].ValidUntil, now)
	}
	s.render(w, r, "quotes.html", http.StatusOK, view{Title: "Quotes", Crumbs: []crumb{{"Home", "/quotes"}, {"Quotes", ""}},
		Body: listView{Rows: rows, Text: f.Text, Status: f.Status, CanNew: u.Role == user.RoleDesigner,
			Statuses: []quote.Status{quote.Draft, quote.Issued, quote.Accepted, quote.Rejected, quote.Expired}}})
}

func (s *Server) quoteNew(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, err := s.svc.NewDraft(r.Context(), u)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	http.Redirect(w, r, "/quotes/"+strconv.FormatInt(q.ID, 10), http.StatusSeeOther)
}

type groupView struct {
	Name     string
	Subtotal int64
	Lines    []pricing.Line
}

var baseGroupNames = []struct {
	G    pricing.Group
	Name string
}{
	{pricing.GroupMaterial, "Material"}, {pricing.GroupLabour, "Labour"}, {pricing.GroupMachine, "Machine"},
	{pricing.GroupSetup, "Setup"}, {pricing.GroupComplexity, "Complexity"},
}

func groupsOf(r *pricing.Result) []groupView {
	var out []groupView
	for _, g := range baseGroupNames {
		out = append(out, groupView{g.Name, r.Subtotal(g.G).Int(), r.LinesFor(g.G)})
	}
	return out
}

type showView struct {
	Q          *quote.Quote
	Spec       quote.Spec
	Rows       []rowView
	Res        *pricing.Result
	Groups     []groupView
	Status     quote.Status
	Frozen     bool
	CanRespond bool
	CanRevise  bool
	Binder     string
	Shipping   string
}

// viewQuote shows a quote that is not being edited: issued quotes from their
// stored snapshot, drafts (seen by other roles) from a live pricing.
func (s *Server) viewQuote(w http.ResponseWriter, r *http.Request, u *user.User, q *quote.Quote) {
	env, err := s.svc.Env(r.Context(), q.RuleVersion)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "Could not load the rule set for this quote.")
		return
	}
	sv := showView{Q: q, Spec: q.Spec, Status: q.Status, Frozen: q.IssuedSpec != nil}
	if q.IssuedSpec != nil {
		sv.Spec = *q.IssuedSpec
		var res pricing.Result
		if err := json.Unmarshal(q.IssuedResult, &res); err != nil {
			s.fail(w, r, http.StatusInternalServerError, "The stored quote could not be read.")
			return
		}
		sv.Res = &res
	} else if ev, err := s.svc.Evaluate(r.Context(), q, service.EvalOptions{}); err == nil && ev.Yours != nil {
		sv.Res = ev.Yours.Result
	}
	if sv.Res != nil {
		sv.Groups = groupsOf(sv.Res)
	}
	sv.Rows = s.buildRows(env.Set, sv.Spec, s.checkOnly(env, sv.Spec))
	if b, ok := env.Set.Binder(sv.Spec.BinderID); ok {
		sv.Binder = b.Name
	}
	if m, ok := env.Set.ShippingMethod(sv.Spec.ShippingMethodID); ok {
		sv.Shipping = m.Name
	}
	sv.CanRespond = u.Role == user.RoleDesigner && q.Status == quote.Issued
	sv.CanRevise = u.Role == user.RoleDesigner && q.Status != quote.Draft && q.SupersededBy == 0
	s.render(w, r, "view.html", http.StatusOK, view{Title: "Quote " + q.DisplayRef(), Body: sv,
		Crumbs: []crumb{{"Home", "/quotes"}, {"Quotes", "/quotes"}, {q.DisplayRef(), ""}}})
}

func (s *Server) selectOption(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	if err := s.svc.Select(r.Context(), u, q, r.FormValue("option")); err != nil {
		s.serviceError(w, r, err)
		return
	}
	http.Redirect(w, r, "/quotes/"+strconv.FormatInt(q.ID, 10)+"/compare?"+carryToggles(r)+"&f=selected#cards", http.StatusSeeOther)
}

// planMode reads the planning mode a form carries, or "" for the default.
func planMode(r *http.Request) string {
	if m := r.FormValue("plan"); service.ValidMode(m) {
		return m
	}
	return ""
}

func carryToggles(r *http.Request) string {
	v := "v=1"
	if m := planMode(r); m != "" {
		v += "&plan=" + m
	}
	if r.FormValue("breakdown") == "on" {
		v += "&breakdown=on"
	}
	if r.FormValue("suggestions") == "on" {
		v += "&suggestions=on"
	}
	return v
}

func (s *Server) approve(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	if err := s.svc.Approve(r.Context(), u, q); err != nil {
		s.serviceError(w, r, err)
		return
	}
	http.Redirect(w, r, "/quotes/"+strconv.FormatInt(q.ID, 10)+"/compare?"+carryToggles(r)+"&f=approved", http.StatusSeeOther)
}

func (s *Server) issue(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	base := "/quotes/" + strconv.FormatInt(q.ID, 10)
	switch err := s.svc.Issue(r.Context(), u, q, planMode(r)); {
	case err == nil:
		http.Redirect(w, r, base+"?f=issued", http.StatusSeeOther)
	case errors.Is(err, service.ErrApprovalRequired):
		http.Redirect(w, r, base+"/compare?"+carryToggles(r)+"&f=needs-approval", http.StatusSeeOther)
	default:
		s.serviceError(w, r, err)
	}
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	accept := r.FormValue("answer") == "accept"
	if err := s.svc.Respond(r.Context(), u, q, accept); err != nil {
		s.serviceError(w, r, err)
		return
	}
	flash := "rejected"
	if accept {
		flash = "accepted"
	}
	http.Redirect(w, r, "/quotes/"+strconv.FormatInt(q.ID, 10)+"?f="+flash, http.StatusSeeOther)
}

func (s *Server) revise(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	n, err := s.svc.Revise(r.Context(), u, q)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	http.Redirect(w, r, "/quotes/"+strconv.FormatInt(n.ID, 10)+"?f=revised", http.StatusSeeOther)
}
