package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"adediiji.uk/uos-pike-textile-dss/internal/check"
	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/service"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

type cardView struct {
	Key         string
	Title       string
	Opt         *service.Option
	Materials   int
	Colourways  int
	Edges       string
	StripURL    string
	Selected    bool
	Dimmed      bool
	Groups      []groupView
	Breakdown   bool
	Explanation []string
	Saving      int64
	Empty       bool
	ShiftText   string
	PlanSource  string
	PlanMode    string
	Fallback    string
	Overtime    string
	Drivers     []string
}

type compareView struct {
	Q               *quote.Quote
	Ev              *service.Evaluation
	Yours           cardView
	Suggested       *cardView
	ShowBreakdown   bool
	ShowSuggestions bool
	Chosen          *service.Option
	NeedsApproval   bool
	Approved        bool
	CanApprove      bool
	CanSelect       bool
	Mode            string
	Fallback        string
	CanIssue        bool
	Late            bool
}

func (s *Server) checkOnly(env *service.Env, sp quote.Spec) check.Result {
	return check.Spec(env.Set, s.svc.Colours, sp)
}

func edgeSummary(set *rules.Set, sp quote.Spec) string {
	var names []string
	seen := map[string]bool{}
	for _, sw := range sp.Swatches {
		if seen[sw.EdgeID] {
			continue
		}
		seen[sw.EdgeID] = true
		if e, ok := set.Edge(sw.EdgeID); ok {
			names = append(names, e.Name)
		}
	}
	if len(names) > 2 {
		return names[0] + ", " + names[1] + " and " + strconv.Itoa(len(names)-2) + " more"
	}
	return strings.Join(names, ", ")
}

func (s *Server) card(env *service.Env, key, title string, opt *service.Option, q *quote.Quote, breakdown bool) cardView {
	c := cardView{Key: key, Title: title, Opt: opt, Breakdown: breakdown,
		Selected: q.Selected == key, Dimmed: q.Selected != "" && q.Selected != key}
	if opt == nil {
		c.Empty = true
		return c
	}
	c.Materials, c.Colourways = len(opt.Spec.Swatches), opt.Spec.Colourways()
	c.Edges = edgeSummary(env.Set, opt.Spec)
	c.Groups = groupsOf(opt.Result)
	c.Explanation, c.Saving = opt.Explanation, opt.Saving
	c.PlanSource, c.PlanMode, c.Fallback, c.Drivers = opt.Plan.Source, string(opt.Plan.Mode), opt.Plan.Fallback, opt.Plan.Drivers
	if m := opt.Plan.OvertimeMinutes; m > 0 {
		c.Overtime = fmt.Sprintf("%.0f minutes of overtime, about %s in premium pay", m, opt.Plan.OvertimeCost)
	}
	var hexes []string
	for _, sw := range opt.Spec.Swatches {
		if col, ok := s.svc.Colours.Get(sw.ColourID); ok {
			hexes = append(hexes, col.Hex)
		}
	}
	c.StripURL = "/strip.svg?h=" + url.QueryEscape(strings.Join(hexes, ","))
	return c
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	base := "/quotes/" + strconv.FormatInt(q.ID, 10)
	if q.Status != quote.Draft {
		http.Redirect(w, r, base, http.StatusSeeOther)
		return
	}
	qs := r.URL.Query()
	cv := compareView{Q: q, ShowBreakdown: qs.Get("breakdown") == "on", ShowSuggestions: true}
	if qs.Get("v") == "1" {
		cv.ShowSuggestions = qs.Get("suggestions") == "on"
	}
	if q.Selected == quote.OptionSuggested {
		cv.ShowSuggestions = true
	}
	mode := qs.Get("plan")
	ev, err := s.svc.Evaluate(r.Context(), q, service.EvalOptions{Suggestions: cv.ShowSuggestions, Optimise: true, Mode: mode})
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "Could not price this quote.")
		return
	}
	if ev.Err != nil || ev.Yours == nil {
		http.Redirect(w, r, base+"?f=fix", http.StatusSeeOther)
		return
	}
	cv.Ev, cv.Mode = ev, ev.Mode
	cv.Fallback = ev.Yours.Plan.Fallback
	cv.Yours = s.card(ev.Env, quote.OptionYours, "Your configuration", ev.Yours, q, cv.ShowBreakdown)
	if cv.ShowSuggestions {
		c := s.card(ev.Env, quote.OptionSuggested, "Suggested", ev.Best, q, cv.ShowBreakdown)
		if ev.Best != nil {
			switch d := ev.Best.DeliveryShift; {
			case d > 0:
				c.ShiftText = "Delivery increases by " + plural(d, "day")
			case d < 0:
				c.ShiftText = "Delivery arrives " + plural(-d, "day") + " sooner"
			}
		}
		cv.Suggested = &c
	}
	switch q.Selected {
	case quote.OptionYours:
		cv.Chosen = ev.Yours
	case quote.OptionSuggested:
		cv.Chosen = ev.Best
	}
	cv.CanSelect = u.Role == user.RoleDesigner
	if cv.Chosen != nil {
		cv.NeedsApproval = cv.Chosen.Result.RequiresApproval
		cv.Approved = q.ApprovedBy != ""
		cv.CanApprove = u.Role == user.RoleManager && cv.NeedsApproval && !cv.Approved
		cv.CanIssue = u.Role == user.RoleDesigner && (!cv.NeedsApproval || cv.Approved)
	}
	cv.Late = !ev.ExpectedOK
	s.render(w, r, "compare.html", http.StatusOK, view{Title: "Compare " + q.DisplayRef(), Body: cv,
		Crumbs: []crumb{{"Home", "/quotes"}, {"Quotes", "/quotes"}, {q.DisplayRef(), base}, {"Compare", ""}}})
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}
