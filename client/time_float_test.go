package client

import (
	"testing"
	"time"
)

// A date written as seconds with a fraction is read digit for digit and written back as it came, a string of one and an
// exponent are read too, and null and 0 are no date.
func TestUnixFloat(t *testing.T) {
	t.Parallel()

	for data, want := range map[string]time.Time{
		"1796786040.123456":    time.Unix(1796786040, 123456000),
		`"1796786040.5"`:       time.Unix(1796786040, 500000000),
		"1796786040":           time.Unix(1796786040, 0),
		"1796786040.123456789": time.Unix(1796786040, 123456789),
		"1.79678604e9":         time.Unix(1796786040, 0),
		"-1.5":                 time.Unix(-2, 500000000),
		"null":                 {},
		"0":                    {},
		"0.0":                  {},
	} {
		got, err := ParseUnixFloat([]byte(data))
		if err != nil || !got.Equal(want) || (!want.IsZero() && got.Location() != time.UTC) {
			t.Errorf("ParseUnixFloat(%s) = %v, %v, want %v", data, got, err, want.UTC())
		}
	}
	if _, err := ParseUnixFloat([]byte(`"yesterday"`)); err == nil {
		t.Error("a date that is no number was read")
	}

	for want, at := range map[string]time.Time{
		"1796786040.123456": time.Unix(1796786040, 123456000),
		"1796786040":        time.Unix(1796786040, 0),
		"1796786040.5":      time.Unix(1796786040, 500000000),
		"-1.5":              time.Unix(-2, 500000000),
		"-0.25":             time.Unix(-1, 750000000),
	} {
		if got := FormatUnixFloat(at); got != want {
			t.Errorf("FormatUnixFloat(%v) = %s, want %s", at.UTC(), got, want)
		}
	}
}
