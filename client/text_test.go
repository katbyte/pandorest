package client_test

import (
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

type (
	seriesID int64
	kind     string
)

// An option is set from text as its type reads it, left alone by empty text, and a refusal names the option and what it takes.
func TestSetFromText(t *testing.T) {
	t.Parallel()

	var (
		whole  *int
		wide   *int64
		small  *float32
		number *float64
		flag   *bool
		id     seriesID
		kinds  []kind
		ids    []seriesID
	)
	for _, err := range []error{
		client.SetNumber(&whole, "ttl", " 3600 "), client.SetNumber(&wide, "size", "9000000000"), client.SetNumber(&small, "ratio", "1.5"), client.SetNumber(&number, "weight", "2.25"),
		client.SetBool(&flag, "enabled", "1"), client.SetWhole(&id, "seriesId", "42"), client.SetWholes(&ids, "ids", "1, 2,3"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	client.SetTexts(&kinds, "a,b c,")
	if *whole != 3600 || *wide != 9000000000 || *small != 1.5 || *number != 2.25 || !*flag || id != 42 || !slices.Equal(ids, []seriesID{1, 2, 3}) || !slices.Equal(kinds, []kind{"a", "b c", ""}) {
		t.Errorf("set %d %d %v %v %t %d %v %q", *whole, *wide, *small, *number, *flag, id, ids, kinds)
	}

	// empty text sets nothing, so what was set stays
	_ = client.SetNumber(&whole, "ttl", "")
	_ = client.SetBool(&flag, "enabled", "")
	_ = client.SetWhole(&id, "seriesId", "")
	_ = client.SetWholes(&ids, "ids", "")
	client.SetTexts(&kinds, "")
	if *whole != 3600 || !*flag || id != 42 || len(ids) != 3 || len(kinds) != 3 {
		t.Errorf("empty text set %d %t %d %v %q", *whole, *flag, id, ids, kinds)
	}

	for want, err := range map[string]error{
		`ttl is a whole number, and "soon" is not one`:             client.SetNumber(&whole, "ttl", "soon"),
		`size is a whole number, and "1.5" is not one`:             client.SetNumber(&wide, "size", "1.5"),
		`ratio is a number, and "half" is not one`:                 client.SetNumber(&small, "ratio", "half"),
		`weight is a number, and "heavy" is not one`:               client.SetNumber(&number, "weight", "heavy"),
		`enabled is true or false, and "maybe" is neither`:         client.SetBool(&flag, "enabled", "maybe"),
		`seriesId is a whole number, and "x" is not one`:           client.SetWhole(&id, "seriesId", "x"),
		`ids is whole numbers comma separated, and "1,two" is not`: client.SetWholes(&ids, "ids", "1,two"),
	} {
		if err == nil || err.Error() != want {
			t.Errorf("a refusal = %v, want %s", err, want)
		}
	}
	if *whole != 3600 || len(ids) != 3 {
		t.Errorf("a refusal changed what was set: %d %v", *whole, ids)
	}
}
