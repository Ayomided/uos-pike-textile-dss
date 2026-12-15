package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"

	"adediiji.uk/uos-pike-textile-dss/internal/quote"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

type QuoteFilter struct {
	Text              string
	Status            string
	IncludeSuperseded bool
	Limit             int
}

const quoteCols = `q.id, q.seq, q.revision, q.ref, q.status, q.client, q.contact, q.contact_address, q.delivery_address, q.notes,
	q.designer_id, u.name, q.expected_date, q.estimated_date, q.spec_json, q.rule_version, q.selected, q.approved_by, q.approved_at,
	q.issued_at, q.valid_until, q.issued_spec_json, q.issued_result_json, q.base_cost, q.total, q.superseded_by, q.created_at, q.updated_at`

func (s *Store) InsertQuote(ctx context.Context, q *quote.Quote, refFn func(seq int64) string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if q.Seq == 0 {
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) + 1 FROM quotes").Scan(&q.Seq); err != nil {
			return err
		}
	}
	if q.Revision == 0 {
		q.Revision = 1
	}
	q.Ref = refFn(q.Seq)
	spec, err := json.Marshal(q.Spec)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO quotes
	    (seq, revision, ref, status, client, contact, contact_address, delivery_address, notes, designer_id,
	     expected_date, estimated_date, spec_json, rule_version, selected, created_at, updated_at)
	    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, q.Seq, q.Revision, q.Ref, string(q.Status), q.Client, q.Contact, q.ContactAddress, q.DeliveryAddress, q.Notes, q.DesignerID,
		utils.DateStr(q.ExpectedDate), utils.DateStr(q.EstimatedDate), string(spec), q.RuleVersion, q.Selected, utils.TimeStr(q.CreatedAt), utils.TimeStr(q.UpdatedAt))
	if err != nil {
		return err
	}
	if q.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateQuote(ctx context.Context, q *quote.Quote) error {
	spec, err := json.Marshal(q.Spec)
	if err != nil {
		return err
	}
	var issuedSpec []byte
	if q.IssuedSpec != nil {
		if issuedSpec, err = json.Marshal(q.IssuedSpec); err != nil {
			return err
		}
	}
	res, err := s.db.ExecContext(ctx, `UPDATE quotes SET status = ?, client = ?, contact = ?, contact_address = ?, delivery_address = ?,
	    notes = ?, expected_date = ?, estimated_date = ?, spec_json = ?, rule_version = ?, selected = ?, approved_by = ?,
	    approved_at = ?, issued_at = ?, valid_until = ?, issued_spec_json = ?, issued_result_json = ?, base_cost = ?,
	    total = ?, superseded_by = ?, updated_at = ? WHERE id = ?`,
		string(q.Status), q.Client, q.Contact, q.ContactAddress, q.DeliveryAddress, q.Notes, utils.DateStr(q.ExpectedDate), utils.DateStr(q.EstimatedDate),
		string(spec), q.RuleVersion, q.Selected, q.ApprovedBy, utils.TimeStr(q.ApprovedAt), utils.TimeStr(q.IssuedAt), utils.DateStr(q.ValidUntil),
		string(issuedSpec), string(q.IssuedResult), q.BaseCost, q.Total, q.SupersededBy, utils.TimeStr(q.UpdatedAt), q.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Quote(ctx context.Context, id int64) (*quote.Quote, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+quoteCols+" FROM quotes q JOIN users u ON u.id = q.designer_id WHERE q.id = ?", id)
	q, err := scanQuote(row)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	return q, err
}

func (s *Store) ListQuotes(ctx context.Context, f QuoteFilter) ([]quote.Summary, error) {
	where, args := "1 = 1", []any{}
	if f.Text != "" {
		where += " AND (q.ref LIKE ? ESCAPE '\\' OR q.client LIKE ? ESCAPE '\\' OR q.contact LIKE ? ESCAPE '\\')"
		p := likePattern(f.Text)
		args = append(args, p, p, p)
	}
	if f.Status != "" {
		where += " AND q.status = ?"
		args = append(args, f.Status)
	}
	if !f.IncludeSuperseded {
		where += " AND q.superseded_by = 0"
	}
	if f.Limit <= 0 {
		f.Limit = 200
	}
	args = append(args, f.Limit)
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.ref, q.revision, q.status, q.client, u.name, q.expected_date, q.base_cost, q.total,
	    q.valid_until, q.superseded_by, q.updated_at
	    FROM quotes q JOIN users u ON u.id = q.designer_id WHERE `+where+" ORDER BY q.updated_at DESC, q.id DESC LIMIT ?", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []quote.Summary
	for rows.Next() {
		var r quote.Summary
		var status, exp, valid, upd string
		if err := rows.Scan(&r.ID, &r.Ref, &r.Revision, &status, &r.Client, &r.DesignerName, &exp, &r.BaseCost, &r.Total, &valid, &r.SupersededBy, &upd); err != nil {
			return nil, err
		}
		r.Status, r.ExpectedDate, r.ValidUntil, r.UpdatedAt = quote.Status(status), utils.ParseDate(exp), utils.ParseDate(valid), utils.ParseTimeStr(upd)
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanQuote(r *sql.Row) (*quote.Quote, error) {
	q := &quote.Quote{}
	var status, exp, est, spec, approvedAt, issuedAt, valid, issuedSpec, issuedResult, created, updated string
	err := r.Scan(&q.ID, &q.Seq, &q.Revision, &q.Ref, &status, &q.Client, &q.Contact, &q.ContactAddress, &q.DeliveryAddress, &q.Notes,
		&q.DesignerID, &q.DesignerName, &exp, &est, &spec, &q.RuleVersion, &q.Selected, &q.ApprovedBy, &approvedAt,
		&issuedAt, &valid, &issuedSpec, &issuedResult, &q.BaseCost, &q.Total, &q.SupersededBy, &created, &updated)
	if err != nil {
		return nil, err
	}
	q.Status = quote.Status(status)
	q.ExpectedDate, q.EstimatedDate, q.ValidUntil = utils.ParseDate(exp), utils.ParseDate(est), utils.ParseDate(valid)
	q.ApprovedAt, q.IssuedAt, q.CreatedAt, q.UpdatedAt = utils.ParseTimeStr(approvedAt), utils.ParseTimeStr(issuedAt), utils.ParseTimeStr(created), utils.ParseTimeStr(updated)
	if err := json.Unmarshal([]byte(spec), &q.Spec); err != nil {
		return nil, fmt.Errorf("store: quote %d spec: %w", q.ID, err)
	}
	if issuedSpec != "" {
		q.IssuedSpec = &quote.Spec{}
		if err := json.Unmarshal([]byte(issuedSpec), q.IssuedSpec); err != nil {
			return nil, fmt.Errorf("store: quote %d issued spec: %w", q.ID, err)
		}
	}
	if issuedResult != "" {
		q.IssuedResult = []byte(issuedResult)
	}
	return q, nil
}
