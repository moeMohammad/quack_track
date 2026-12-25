// Package timefmt formats API timestamps.
package timefmt

import "time"

// RFC3339 formats value in UTC, and a zero time as "".
func RFC3339(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func RFC3339Pointer(value *time.Time) *string {
	if value == nil {
		return nil
	}
	return new(RFC3339(*value))
}
