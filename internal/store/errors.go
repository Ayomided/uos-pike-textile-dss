package store

import (
	"database/sql"
	"errors"
)

var ErrNotFound = errors.New("store: not found")

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
