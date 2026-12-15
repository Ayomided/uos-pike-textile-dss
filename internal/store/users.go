package store

import (
	"context"

	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

func (s *Store) SeedUsers(ctx context.Context, users []user.User) error {
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for _, u := range users {
		if _, err := s.db.ExecContext(ctx, "INSERT INTO users (id, name, role) VALUES (?, ?, ?)", u.ID, u.Name, u.Role); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) User(ctx context.Context, id int64) (*user.User, error) {
	u := &user.User{}
	err := s.db.QueryRowContext(ctx, "SELECT id, name, role FROM users WHERE id = ?", id).Scan(&u.ID, &u.Name, &u.Role)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Store) Users(ctx context.Context) ([]user.User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, role FROM users ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []user.User
	for rows.Next() {
		var u user.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Role); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
