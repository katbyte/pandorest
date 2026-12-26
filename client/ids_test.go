package client_test

import (
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// A list of plain numbers or text becomes a list of a kind of id, an empty one stays empty and none stays none; a list of ids joins into one value.
func TestIDs(t *testing.T) {
	t.Parallel()

	type seriesID int
	type fileID int64
	type itemID string

	if got := client.IDs[seriesID]([]int{3, 1, 2}); !slices.Equal(got, []seriesID{3, 1, 2}) {
		t.Errorf("IDs of ints = %v", got)
	}
	if got := client.IDs[fileID]([]seriesID{7}); !slices.Equal(got, []fileID{7}) {
		t.Errorf("IDs of another kind of id = %v", got)
	}
	if got := client.IDs[seriesID]([]int64{}); got == nil || len(got) != 0 {
		t.Errorf("IDs of an empty list = %#v, want empty and not nil", got)
	}
	if got := client.IDs[seriesID, int](nil); got != nil {
		t.Errorf("IDs of no list = %#v, want nil", got)
	}

	if got := client.StringIDs[itemID]([]string{"a", "b"}); !slices.Equal(got, []itemID{"a", "b"}) {
		t.Errorf("StringIDs = %v", got)
	}
	if got := client.StringIDs[itemID]([]string{}); got == nil || len(got) != 0 {
		t.Errorf("StringIDs of an empty list = %#v, want empty and not nil", got)
	}
	if got := client.StringIDs[itemID, string](nil); got != nil {
		t.Errorf("StringIDs of no list = %#v, want nil", got)
	}

	if got := client.Joined([]seriesID{3, 1, 2}); got != "3,1,2" {
		t.Errorf("Joined numbers = %q", got)
	}
	if got := client.Joined([]itemID{"a", "b"}); got != "a,b" {
		t.Errorf("Joined text = %q", got)
	}
	if got := client.Joined([]fileID{9}) + client.Joined[int](nil); got != "9" {
		t.Errorf("Joined one, then none = %q", got)
	}
}
