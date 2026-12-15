package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/check"
	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/service"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

type rowView struct {
	N            int
	MaterialID   string
	MaterialName string
	EdgeName     string
	ColourInput  string
	ColourID     string
	ColourName   string
	Hex          string
	EdgeID       string
	Class        string
	DiffLabel    string
	DiffScore    int
	PreviewURL   string
	First, Last  bool
	Msgs         []check.Violation
}

type binderOpt struct {
	ID, Name string
	Max      int
}

type captureView struct {
	Q        *quote.Quote
	Set      *rules.Set
	Check    check.Result
	Rows     []rowView
	Binders  []binderOpt
	Calc     *service.Option
	CalcMode string
	Late     bool
	Rush     bool
	Problems []check.Violation
	CheckURL string
	Editable bool
}

func (s *Server) buildRows(set *rules.Set, sp quote.Spec, chk check.Result) []rowView {
	rows := make([]rowView, 0, len(sp.Swatches))
	for i, sw := range sp.Swatches {
		n := i + 1
		rv := rowView{N: n, MaterialID: sw.MaterialID, ColourInput: sw.ColourID, EdgeID: sw.EdgeID,
			Hex: fallbackHex, First: i == 0, Last: i == len(sp.Swatches)-1}
		if col, ok := s.svc.Colours.Get(sw.ColourID); ok {
			rv.ColourID, rv.ColourName, rv.Hex = col.ID, col.Name, col.Hex
		}
		if m, ok := set.Material(sw.MaterialID); ok {
			rv.Class, rv.MaterialName = m.FabricClass, m.Name
			if d, ok := set.Difficulty(m.Difficulty); ok {
				rv.DiffLabel, rv.DiffScore = d.Label, d.Score
			}
		}
		rv.PreviewURL = "/swatch.svg?hex=" + url.QueryEscape(rv.Hex) + "&class=" + url.QueryEscape(rv.Class)
		if e, ok := set.Edge(sw.EdgeID); ok {
			rv.EdgeName = e.Name
		}
		prefix := fmt.Sprintf("swatch.%d", n)
		for _, v := range chk.Violations {
			if v.Field == prefix || strings.HasPrefix(v.Field, prefix+".") {
				rv.Msgs = append(rv.Msgs, v)
			}
		}
		rows = append(rows, rv)
	}
	return rows
}

func (v captureView) Msgs(field string) []check.Violation { return v.Check.ForField(field) }

func (s *Server) binders(set *rules.Set) []binderOpt {
	var out []binderOpt
	for _, l := range set.Constraints.AllowedBinders {
		name := l.ID
		if b, ok := set.Binder(l.ID); ok {
			name = b.Name
		}
		out = append(out, binderOpt{l.ID, name, l.MaxSwatches})
	}
	return out
}

func (s *Server) quoteShow(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	if q.Status == quote.Draft && u.Role == user.RoleDesigner {
		s.capture(w, r, u, q)
		return
	}
	s.viewQuote(w, r, u, q)
}

func (s *Server) capture(w http.ResponseWriter, r *http.Request, u *user.User, q *quote.Quote) {
	ev, err := s.svc.Evaluate(r.Context(), q, service.EvalOptions{Optimise: r.URL.Query().Get("calc") == "1"})
	if err != nil {
		s.log.Error("evaluate", "quote", q.ID, "err", err)
		s.fail(w, r, http.StatusInternalServerError, "Could not load the rule set for this quote.")
		return
	}
	cv := captureView{Q: q, Set: ev.Env.Set, Check: ev.Check, Binders: s.binders(ev.Env.Set), Rush: ev.Rush,
		CheckURL: "/api/quotes/" + strconv.FormatInt(q.ID, 10) + "/check", Editable: true}
	cv.Rows = s.buildRows(ev.Env.Set, q.Spec, ev.Check)
	for _, v := range ev.Check.Violations {
		if !strings.HasPrefix(v.Field, "swatch.") {
			cv.Problems = append(cv.Problems, v)
		}
	}
	if r.URL.Query().Get("calc") == "1" && ev.Yours != nil {
		cv.Calc, cv.CalcMode = ev.Yours, ev.Mode
		cv.Late = !ev.ExpectedOK
	}
	s.render(w, r, "capture.html", http.StatusOK, view{Title: "Quote " + q.DisplayRef(), Body: cv,
		Crumbs: []crumb{{"Home", "/quotes"}, {"Quotes", "/quotes"}, {q.DisplayRef(), ""}}})
}

func (s *Server) applyForm(q *quote.Quote, f url.Values) {
	q.Client = strings.TrimSpace(f.Get("client"))
	q.Contact = strings.TrimSpace(f.Get("contact"))
	q.ContactAddress = strings.TrimSpace(f.Get("contact_address"))
	q.DeliveryAddress = strings.TrimSpace(f.Get("delivery_address"))
	q.Notes = strings.TrimSpace(f.Get("notes"))
	q.ExpectedDate = time.Time{}
	if d, err := time.Parse("2006-01-02", f.Get("expected_date")); err == nil {
		q.ExpectedDate = d
	}
	sp := &q.Spec
	sp.WidthMM, sp.HeightMM, sp.Books = utils.OrZero(strconv.Atoi(f.Get("width_mm"))), utils.OrZero(strconv.Atoi(f.Get("height_mm"))), utils.OrZero(strconv.Atoi(f.Get("books")))
	sp.BinderID, sp.ShippingMethodID, sp.CustomerTier = f.Get("binder"), f.Get("shipping_method"), f.Get("customer_tier")

	mats, cols, edges := f["row_material"], f["row_colour"], f["row_edge"]
	n := len(mats)
	for _, l := range []int{len(cols), len(edges)} {
		if l > n {
			n = l
		}
	}
	rows := make([]quote.Swatch, 0, n)
	for i := 0; i < n; i++ {
		var sw quote.Swatch
		if i < len(mats) {
			sw.MaterialID = mats[i]
		}
		if i < len(edges) {
			sw.EdgeID = edges[i]
		}
		if i < len(cols) {
			in := strings.TrimSpace(cols[i])
			if id, ok := s.svc.Colours.Resolve(in); ok {
				in = id
			}
			sw.ColourID = in
		}
		rows = append(rows, sw)
	}
	if len(rows) == 0 {
		rows = []quote.Swatch{{}}
	}
	sp.Swatches = rows
}

func applyRowAction(sp *quote.Spec, action string) {
	verb, arg, _ := strings.Cut(action, ":")
	i := utils.OrZero(strconv.Atoi(arg)) - 1
	rows := sp.Swatches
	switch verb {
	case "add_row":
		var blank quote.Swatch
		if len(rows) > 0 {
			blank.MaterialID, blank.EdgeID = rows[len(rows)-1].MaterialID, rows[len(rows)-1].EdgeID
		}
		sp.Swatches = append(rows, blank)
	case "remove":
		if i >= 0 && i < len(rows) {
			sp.Swatches = append(rows[:i:i], rows[i+1:]...)
			if len(sp.Swatches) == 0 {
				sp.Swatches = []quote.Swatch{{}}
			}
		}
	case "up":
		if i > 0 && i < len(rows) {
			rows[i-1], rows[i] = rows[i], rows[i-1]
		}
	case "down":
		if i >= 0 && i < len(rows)-1 {
			rows[i], rows[i+1] = rows[i+1], rows[i]
		}
	}
}

func (s *Server) quoteSave(w http.ResponseWriter, r *http.Request, u *user.User) {
	q, ok := s.loadQuote(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, r, http.StatusBadRequest, "Could not read the form.")
		return
	}
	if q.Status != quote.Draft || u.Role != user.RoleDesigner {
		s.fail(w, r, http.StatusForbidden, "Only a designer can edit a draft quote.")
		return
	}
	s.applyForm(q, r.PostForm)
	action := r.PostForm.Get("action")
	applyRowAction(&q.Spec, action)
	save := s.svc.Save
	if action == "calculate" {
		save = s.svc.Calculate
	}
	if err := save(r.Context(), u, q); err != nil {
		s.serviceError(w, r, err)
		return
	}
	base := "/quotes/" + strconv.FormatInt(q.ID, 10)
	switch action {
	case "calculate":
		http.Redirect(w, r, base+"?calc=1#cost", http.StatusSeeOther)
	case "generate":
		ev, err := s.svc.Evaluate(r.Context(), q, service.EvalOptions{})
		if err != nil || ev.Yours == nil {
			http.Redirect(w, r, base+"?f=fix", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, base+"/compare", http.StatusSeeOther)
	case "add_row", "save":
		http.Redirect(w, r, base+"?f=saved#swatches", http.StatusSeeOther)
	default:
		http.Redirect(w, r, base+"#swatches", http.StatusSeeOther)
	}
}
