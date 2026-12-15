package store

import (
	"context"
	"fmt"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

type RuleSetRow struct {
	Version       string
	Status        RuleStatus
	EffectiveFrom string
	CreatedAt     time.Time
	CreatedBy     string
	PublishedAt   time.Time
}

type RuleStatus string

const (
	RuleDraft     RuleStatus = "draft"
	RulePublished RuleStatus = "published"
	RuleRetired   RuleStatus = "retired"
)

func (r RuleStatus) String() string {
	return string(r)
}

func (s *Store) SaveRuleSet(ctx context.Context, version, effective, by string, status RuleStatus, files rules.Files, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO rule_sets
	    (version, status, effective_from, constraints_json, costing_json, capacity_json, calendar_json, created_at, created_by, published_at)
	    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	    ON CONFLICT (version) DO UPDATE SET
	        effective_from = excluded.effective_from, constraints_json = excluded.constraints_json,
	        costing_json = excluded.costing_json, capacity_json = excluded.capacity_json,
	        calendar_json = excluded.calendar_json, created_by = excluded.created_by
	    WHERE rule_sets.status = 'draft'`,
		version, status.String(), effective, string(files["constraints.json"]), string(files["costing.json"]),
		string(files["capacity.json"]), string(files["calendar.json"]), utils.TimeStr(now), by, publishedAt(status, now))
	return fmt.Errorf("with status := %s, %w", status, err)
}

func (s *Store) RuleSetFiles(ctx context.Context, version string) (rules.Files, string, error) {
	var c, k, p, cal, status string
	err := s.db.QueryRowContext(ctx, "SELECT constraints_json, costing_json, capacity_json, calendar_json, status FROM rule_sets WHERE version = ?", version).
		Scan(&c, &k, &p, &cal, &status)
	if isNoRows(err) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return rules.Files{"constraints.json": []byte(c), "costing.json": []byte(k), "capacity.json": []byte(p), "calendar.json": []byte(cal)}, status, nil
}

func (s *Store) RuleSets(ctx context.Context) ([]RuleSetRow, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT version, status, effective_from, created_at, created_by, published_at FROM rule_sets ORDER BY effective_from DESC, created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RuleSetRow
	for rows.Next() {
		var r RuleSetRow
		var c, p string
		if err := rows.Scan(&r.Version, &r.Status, &r.EffectiveFrom, &c, &r.CreatedBy, &p); err != nil {
			return nil, err
		}
		r.CreatedAt, r.PublishedAt = utils.ParseTimeStr(c), utils.ParseTimeStr(p)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) SetRuleStatus(ctx context.Context, version, status string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, "UPDATE rule_sets SET status = ?, published_at = CASE WHEN ? = 'published' AND published_at = '' THEN ? ELSE published_at END WHERE version = ?",
		status, status, utils.TimeStr(now), version)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteDraft(ctx context.Context, version string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM rule_sets WHERE version = ? AND status = 'draft'", version)
	return err
}

func (s *Store) ActiveVersion(ctx context.Context, on time.Time) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT version FROM rule_sets
	    WHERE status = 'published' AND effective_from <= ?
	    ORDER BY effective_from DESC, published_at DESC LIMIT 1`, on.Format("2006-01-02")).Scan(&v)
	if isNoRows(err) {
		return "", ErrNotFound
	}
	return v, err
}

func (s *Store) CountRuleSets(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM rule_sets").Scan(&n)
	return n, err
}

func publishedAt(status RuleStatus, now time.Time) string {
	if status == RulePublished {
		return utils.TimeStr(now)
	}
	return ""
}
