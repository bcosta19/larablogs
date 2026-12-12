package laravelcompat

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// TimestampLayout is how Laravel stores datetime columns in SQLite (always UTC in this app).
const TimestampLayout = "2006-01-02 15:04:05"

// Time is a nullable timestamp stored in Laravel's SQLite format. The zero value is NULL.
type Time struct {
	time.Time
}

// At wraps t as a non-null timestamp, truncated to whole seconds like Laravel stores it.
func At(t time.Time) Time {
	return Time{t.UTC().Truncate(time.Second)}
}

// Now returns the current time as a Laravel timestamp.
func Now() Time {
	return At(time.Now())
}

// Valid reports whether the timestamp is not NULL.
func (t Time) Valid() bool {
	return !t.IsZero()
}

// Ptr returns nil for NULL, which keeps JSON/template code simple.
func (t Time) Ptr() *time.Time {
	if !t.Valid() {
		return nil
	}
	v := t.Time
	return &v
}

// Value implements driver.Valuer. It always writes Laravel's layout so the PHP app can read it.
func (t Time) Value() (driver.Value, error) {
	if !t.Valid() {
		return nil, nil
	}
	return t.UTC().Format(TimestampLayout), nil
}

// Scan implements sql.Scanner. The SQLite driver may hand back text or an already parsed time.
func (t *Time) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*t = Time{}
		return nil
	case time.Time:
		*t = At(v)
		return nil
	case string:
		return t.parse(v)
	case []byte:
		return t.parse(string(v))
	case int64:
		*t = At(time.Unix(v, 0))
		return nil
	default:
		return fmt.Errorf("laravelcompat.Time: cannot scan %T", src)
	}
}

func (t *Time) parse(s string) error {
	if s == "" {
		*t = Time{}
		return nil
	}
	for _, layout := range []string{TimestampLayout, "2006-01-02 15:04:05.999999999", time.RFC3339Nano, "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			*t = At(parsed)
			return nil
		}
	}
	return fmt.Errorf("laravelcompat.Time: unrecognized timestamp %q", s)
}
