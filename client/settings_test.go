package client_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// Text typed for a setting becomes what a setting of its kind holds; what does not read as that kind is refused, and a value that is not text is kept.
func TestSettingValue(t *testing.T) {
	t.Parallel()

	choices := []client.Choice{{Name: "Usenet", Value: 1}, {Name: "Torrent", Value: 2}}
	for _, tc := range []struct {
		name, kind string
		choices    []client.Choice
		given      any
		want       any
		refused    string
	}{
		{name: "a number", kind: "number", given: " 2.5 ", want: 2.5},
		{name: "a kind in capitals", kind: "Number", given: "7", want: 7.0},
		{name: "a number cleared", kind: "number", given: "", want: nil},
		{name: "not a number", kind: "number", given: "lots", refused: `"lots" is not a number`},
		{name: "a checkbox", kind: "checkbox", given: "true", want: true},
		{name: "not a checkbox", kind: "checkbox", given: "maybe", refused: `"maybe" is not true or false`},
		{name: "a choice by name", kind: "select", choices: choices, given: "torrent", want: 2},
		{name: "a choice by value", kind: "select", choices: choices, given: "1", want: 1},
		{name: "not a choice", kind: "select", choices: choices, given: "Carrier pigeon", refused: `"Carrier pigeon" is not one of: Usenet, Torrent`},
		{name: "a choice with none offered", kind: "select", given: "anything", want: "anything"},
		{name: "another kind", kind: "textbox", given: " kept as typed ", want: " kept as typed "},
		{name: "a value that is not text", kind: "number", given: 4, want: 4},
	} {
		got, err := client.SettingValue(tc.kind, tc.choices, tc.given)
		if tc.refused != "" {
			if err == nil || err.Error() != tc.refused {
				t.Errorf("%s: %v, %v, want refused as %s", tc.name, got, err, tc.refused)
			}

			continue
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %#v, %v, want %#v", tc.name, got, err, tc.want)
		}
	}
}

// A setting is found by its name whatever its case and underscores, and its value reads as text, as a number or as a list of whole numbers.
func TestSettingsRead(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		asked string
		same  bool
	}{{"apiKey", true}, {"api_key", true}, {" APIKEY ", true}, {"apiKeys", false}, {"", false}} {
		if got := client.SameSetting("apiKey", tc.asked); got != tc.same {
			t.Errorf("SameSetting(apiKey, %q) = %t", tc.asked, got)
		}
	}

	texts := []string{client.SettingText(nil), client.SettingText("as it is"), client.SettingText(2.0), client.SettingText(2.5), client.SettingText(true), client.SettingText([]any{1.0, "a"})}
	if want := []string{"", "as it is", "2", "2.5", "true", "[1 a]"}; !slices.Equal(texts, want) {
		t.Errorf("SettingText = %q, want %q", texts, want)
	}

	for _, tc := range []struct {
		given any
		want  float64
		ok    bool
	}{{2.5, 2.5, true}, {3, 3, true}, {" 4.5 ", 4.5, true}, {"four", 0, false}, {true, 0, false}, {nil, 0, false}} {
		if got, ok := client.SettingNumber(tc.given); got != tc.want || ok != tc.ok {
			t.Errorf("SettingNumber(%#v) = %v, %t", tc.given, got, ok)
		}
	}

	if got := client.SettingNumbers([]any{2000.0, "5030", "films", 7, nil}); !slices.Equal(got, []int{2000, 5030, 7}) {
		t.Errorf("SettingNumbers = %v", got)
	}
	if got := client.SettingNumbers([]any{}); got == nil || len(got) != 0 {
		t.Errorf("SettingNumbers of an empty list = %#v, want empty and not nil", got)
	}
	if got := client.SettingNumbers("2000,5030"); got != nil {
		t.Errorf("SettingNumbers of what is not a list = %v", got)
	}
}
