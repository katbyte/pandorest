package client_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// list is a server's list of rows numbered from 0, paged as servers page: it may answer no more than most a page whatever is asked for
// (0 for no such cap), or pages of its own fixed length, and gives the total truly, not at all, or as 0 whatever it holds.
type list struct {
	rows, most, fixed int
	total             string
	requests          int
}

func (l *list) page(start, size int) client.Page[int] {
	l.requests++
	if l.most > 0 {
		size = min(size, l.most)
	}

	var items []int
	for i := start; i < min(start+size, l.rows); i++ {
		items = append(items, i)
	}

	switch l.total {
	case "none":
		return client.Page[int]{Items: items}
	case "zero":
		// a generated Window believes no total smaller than the page it came with
		return client.Page[int]{Items: items, Known: len(items) == 0}
	default:
		return client.Page[int]{Items: items, Total: l.rows, Known: true}
	}
}

// byNumber answers a page by its number, counted from first; a server of fixed page length ignores the size asked for.
func (l *list) byNumber(first int) func(number, size int) (client.Page[int], error) {
	return func(number, size int) (client.Page[int], error) {
		if l.fixed > 0 {
			size = l.fixed
		}
		if l.most > 0 {
			size = min(size, l.most)
		}

		return l.page((number-first)*size, size), nil
	}
}

// want is rows offset to offset+limit of a list of rows.
func want(rows, offset, limit int) []int {
	var out []int
	for i := offset; i < min(offset+limit, rows); i++ {
		out = append(out, i)
	}

	return out
}

// A window is the rows asked for and the list's true total however the server pages: honouring the size asked for, answering no more
// than a cap it does not mention, by a fixed length of its own, and with a total, without one or with one that is always 0.
func TestWindowByNumber(t *testing.T) {
	t.Parallel()

	for _, total := range []string{"true", "none", "zero"} {
		for _, shape := range []struct{ most, fixed int }{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {5, 0}, {0, 4}} {
			for rows := range 14 {
				for offset := range 16 {
					for limit := 1; limit <= 7; limit++ {
						// the size asked for first: the window's, or none of a server that fixes its own
						ask := limit
						if shape.fixed > 0 {
							ask = 0
						}
						l := &list{rows: rows, most: shape.most, fixed: shape.fixed, total: total}
						got, n, err := client.WindowByNumber(offset, limit, 1, ask, l.byNumber(1))
						if err != nil || !slices.Equal(got, want(rows, offset, limit)) || n != rows {
							t.Fatalf("total %s, cap %d, fixed %d: rows %d to %d of %d = %v of %d, %v; want %v", total, shape.most, shape.fixed, offset, offset+limit, rows, got, n, err, want(rows, offset, limit))
						}
					}
				}
			}
		}
	}
}

// A window on a server that honours the size and gives the total costs the pages it is on and no more: one page aligned, two across a
// boundary, and one more to prove a short last page is the last. One on a capped server costs the pages it is on by the cap.
func TestWindowByNumberRequests(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name                                string
		rows, most, offset, limit, requests int
	}{
		{"an aligned page", 100, 0, 20, 10, 1},
		{"across two pages", 100, 0, 25, 10, 2},
		{"the first page", 100, 0, 0, 10, 1},
		{"the whole list on the first page", 4, 0, 0, 10, 1},
		{"a short last page", 23, 0, 20, 10, 2},
		{"past the end", 23, 0, 40, 10, 1},
		{"capped, from the start", 100, 5, 0, 10, 2},
		{"capped, further in", 100, 5, 20, 10, 3},
		{"a page from 0", 100, 0, 30, 10, 1},
	} {
		l := &list{rows: tc.rows, most: tc.most, total: "true"}
		got, n, err := client.WindowByNumber(tc.offset, tc.limit, 0, tc.limit, l.byNumber(0))
		if err != nil || !slices.Equal(got, want(tc.rows, tc.offset, tc.limit)) || n != tc.rows || l.requests != tc.requests {
			t.Errorf("%s = %v of %d over %d requests, %v; want %v over %d", tc.name, got, n, l.requests, err, want(tc.rows, tc.offset, tc.limit), tc.requests)
		}
	}
}

// A window by index asks for the rows as they are, and for the rest where the server answers fewer; without a total it counts the list.
func TestWindowByIndex(t *testing.T) {
	t.Parallel()

	for _, total := range []string{"true", "none", "zero"} {
		for _, most := range []int{0, 1, 3, 5} {
			for rows := range 14 {
				for offset := range 16 {
					for limit := 1; limit <= 7; limit++ {
						l := &list{rows: rows, most: most, total: total}
						got, n, err := client.WindowByIndex(offset, limit, func(start, size int) (client.Page[int], error) { return l.page(start, size), nil })
						if err != nil || !slices.Equal(got, want(rows, offset, limit)) || n != rows {
							t.Fatalf("total %s, cap %d: rows %d to %d of %d = %v of %d, %v; want %v", total, most, offset, offset+limit, rows, got, n, err, want(rows, offset, limit))
						}
						if total == "true" && most == 0 && (rows > 0 || offset == 0) && l.requests != 1 {
							t.Fatalf("rows %d to %d of %d took %d requests, want 1", offset, offset+limit, rows, l.requests)
						}
					}
				}
			}
		}
	}
}

// A window takes a limit, treats an offset below 0 as the start, and hands on the error of a page that failed.
func TestWindowRefuses(t *testing.T) {
	t.Parallel()

	l := &list{rows: 9, total: "true"}
	if _, _, err := client.WindowByNumber(0, 0, 1, 0, l.byNumber(1)); err == nil || l.requests != 0 {
		t.Errorf("no limit = %v over %d requests", err, l.requests)
	}
	if _, _, err := client.WindowByIndex(0, -1, func(start, size int) (client.Page[int], error) { return l.page(start, size), nil }); err == nil || l.requests != 0 {
		t.Errorf("a limit below 0 = %v over %d requests", err, l.requests)
	}
	if got, n, err := client.WindowByNumber(-3, 2, 1, 2, l.byNumber(1)); err != nil || !slices.Equal(got, []int{0, 1}) || n != 9 {
		t.Errorf("an offset below 0 = %v of %d, %v", got, n, err)
	}

	down := errors.New("the server went away")
	failing := func(int, int) (client.Page[int], error) { return client.Page[int]{}, down }
	if _, _, err := client.WindowByNumber(0, 2, 1, 2, failing); !errors.Is(err, down) || err.Error() != fmt.Sprintf("loading results: %v", down) {
		t.Errorf("a failed page by number = %v", err)
	}
	if _, _, err := client.WindowByIndex(0, 2, failing); !errors.Is(err, down) {
		t.Errorf("a failed page by index = %v", err)
	}
}

// A count is read from the header a server gives it in, and said to be missing when there is none or it is no count.
func TestHeaderCount(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]int{"137": 137, "0": 0, "": -1, "many": -1, "-1": -1} {
		resp := &http.Response{Header: http.Header{}}
		resp.Header.Set("X-Total-Count", value)
		got, ok := client.HeaderCount(resp, "x-total-count")
		if ok != (want >= 0) || got != max(want, 0) {
			t.Errorf("a count of %q = %d, %t", value, got, ok)
		}
	}
	if _, ok := client.HeaderCount(nil, "X-Total-Count"); ok {
		t.Error("no response has a count")
	}
}
