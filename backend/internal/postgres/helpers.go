package postgres

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// collect passes on a failed query, or scans every row and closes rows.
func collect[T any](rows pgx.Rows, err error, scan func(pgx.Row) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) {
		return scan(row)
	})
}

// found reports a missing row as (zero, false, nil) and passes on other errors.
func found[T any](value T, err error) (T, bool, error) {
	if err == nil {
		return value, true, nil
	}
	var zero T
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return zero, false, err
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func pointerString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
