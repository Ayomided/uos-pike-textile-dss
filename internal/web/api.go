package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/service"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) apiColours(w http.ResponseWriter, r *http.Request, _ *user.User) {
	type item struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Hex  string `json:"hex"`
	}
	out := []item{}
	for _, c := range s.svc.Colours.Search(r.URL.Query().Get("q"), 20) {
		out = append(out, item{c.ID, c.Name, c.Hex})
	}
	writeJSON(w, http.StatusOK, out)
}

type apiMessage struct {
	Field    string `json:"field"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type apiRow struct {
	N          int    `json:"n"`
	PreviewURL string `json:"preview_url"`
	ColourID   string `json:"colour_id"`
	ColourName string `json:"colour_name"`
	DiffLabel  string `json:"difficulty_label"`
	DiffScore  int    `json:"difficulty_score"`
}

func (s *Server) apiCheck(w http.ResponseWriter, r *http.Request, _ *user.User) {
	q, ok := s.apiQuote(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	s.applyForm(q, r.PostForm)
	env, err := s.svc.Env(r.Context(), q.RuleVersion)
	if err != nil {
		http.Error(w, "rule set unavailable", http.StatusInternalServerError)
		return
	}
	chk := s.checkOnly(env, q.Spec)
	resp := struct {
		OK             bool         `json:"ok"`
		Swatches       int          `json:"swatches"`
		SwatchLimit    int          `json:"swatch_limit"`
		Colourways     int          `json:"colourways"`
		ColourwayLimit int          `json:"colourway_limit"`
		Messages       []apiMessage `json:"messages"`
		Rows           []apiRow     `json:"rows"`
	}{OK: chk.OK(), Swatches: chk.Swatches, SwatchLimit: chk.SwatchLimit, Colourways: chk.Colourways, ColourwayLimit: chk.ColourwayLimit,
		Messages: []apiMessage{}, Rows: []apiRow{}}
	for _, v := range chk.Violations {
		resp.Messages = append(resp.Messages, apiMessage{v.Field, string(v.Severity), v.Message})
	}
	for _, rv := range s.buildRows(env.Set, q.Spec, chk) {
		resp.Rows = append(resp.Rows, apiRow{rv.N, rv.PreviewURL, rv.ColourID, rv.ColourName, rv.DiffLabel, rv.DiffScore})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) apiQuote(w http.ResponseWriter, r *http.Request) (*quote.Quote, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return nil, false
	}
	q, err := s.svc.Get(r.Context(), id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return nil, false
	}
	return q, true
}

func (s *Server) apiEvaluation(w http.ResponseWriter, r *http.Request, _ *user.User) {
	q, ok := s.apiQuote(w, r)
	if !ok {
		return
	}
	qs := r.URL.Query()
	ev, err := s.svc.Evaluate(r.Context(), q, service.EvalOptions{Optimise: qs.Get("optimise") == "1", Mode: qs.Get("plan")})
	if err != nil {
		http.Error(w, "could not evaluate", http.StatusInternalServerError)
		return
	}
	type group struct {
		Name     string `json:"name"`
		Subtotal int64  `json:"subtotal_pence"`
	}
	resp := struct {
		RuleVersion      string   `json:"rule_version"`
		Valid            bool     `json:"valid"`
		BaseCost         int64    `json:"base_cost_pence,omitempty"`
		Total            int64    `json:"total_pence,omitempty"`
		Delivery         string   `json:"estimated_delivery,omitempty"`
		DeliverySrc      string   `json:"delivery_source,omitempty"`
		MeetsDate        bool     `json:"meets_expected_date"`
		Groups           []group  `json:"groups,omitempty"`
		NeedsApproval    bool     `json:"requires_approval"`
		Mode             string   `json:"plan_mode"`
		Fallback         string   `json:"fallback_reason,omitempty"`
		Overtime         float64  `json:"overtime_minutes,omitempty"`
		Drivers          []string `json:"drivers,omitempty"`
		SimilarJobs      int      `json:"similar_jobs"`
		Exceptions       []string `json:"exceptions,omitempty"`
		HistorySynthetic bool     `json:"history_synthetic"`
	}{RuleVersion: q.RuleVersion, Valid: ev.Yours != nil, Mode: ev.Mode}
	if ev.Yours != nil {
		res := ev.Yours.Result
		resp.BaseCost, resp.Total = res.BaseCost.Int(), res.Total.Int()
		resp.Delivery, resp.DeliverySrc = ev.Yours.Plan.Delivery.Format("2006-01-02"), ev.Yours.Plan.Source
		resp.MeetsDate, resp.NeedsApproval = ev.ExpectedOK, res.RequiresApproval
		resp.Fallback, resp.Overtime, resp.Drivers = ev.Yours.Plan.Fallback, ev.Yours.Plan.OvertimeMinutes, ev.Yours.Plan.Drivers
		for _, g := range groupsOf(res) {
			resp.Groups = append(resp.Groups, group{g.Name, g.Subtotal})
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
