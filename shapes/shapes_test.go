package shapes

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// rules are a server's, as a service's config would give them: Home Assistant's, cut down to one of each.
var rules = Rules{
	Keyed:        []string{"get_states[].attributes", "GET /api/services[].services"},
	KeyedEnds:    map[string][]string{"config/entity_registry/": {".capabilities", ".options", ".options{}"}},
	FieldEnds:    map[string][]string{"backup/": {".extra_metadata"}},
	AnythingEnds: map[string][]string{"config/entity_registry/": {".capabilities{}", ".options{}{}"}, "frontend/get_system_data": {".value"}, "manifest/": {".zeroconf[]"}, "supervisor/api": {""}},
}

// shaped is the shape of an answer, or the test fails.
func shaped(t *testing.T, place, answer string) *Shape {
	t.Helper()

	s, err := rules.Of(place, []byte(answer))
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestAShapeSaysWhatKindOfValueEachPlaceHolds(t *testing.T) {
	t.Parallel()

	s := shaped(t, "some.list", `[{"id": "a", "count": 2, "ratio": 0.5, "on": true, "gone": null, "tags": ["x"], "empty": []}]`)

	if s.Kind() != Array || s.Items.Kind() != Object {
		t.Fatalf("a list of records is seen as %+v", s)
	}
	for field, want := range map[string]string{"id": String, "count": Integer, "ratio": Number, "on": Boolean, "tags": Array, "empty": Array, "gone": ""} {
		if got := s.Items.Fields[field].Kind(); got != want {
			t.Errorf("%s is seen as %q, want %q", field, got, want)
		}
	}
	if !s.Items.Fields["gone"].Null || s.Items.Fields["id"].Null {
		t.Error("only the field that was null is marked as ever null")
	}
	if s.Items.Fields["tags"].Items.Kind() != String || s.Items.Fields["empty"].Items != nil {
		t.Error("a list's items are what was in it, and nothing when it was empty")
	}
}

func TestMergingKeepsWhatEitherAnswerSaw(t *testing.T) {
	t.Parallel()

	a := shaped(t, "m", `{"name": null, "level": 1, "only_a": "x"}`)
	b := shaped(t, "m", `{"name": "kitchen", "level": 1.5, "only_b": true}`)

	for _, merged := range []*Shape{Merge(a, b), Merge(b, a)} {
		if name := merged.Fields["name"]; name.Kind() != String || !name.Null {
			t.Errorf("a field null once and text once is %+v, want text that may be null", name)
		}
		if merged.Fields["level"].Kind() != Number {
			t.Errorf("a whole number once and a fraction once is %+v, want a number", merged.Fields["level"])
		}
		if !reflect.DeepEqual(merged.Optional, []string{"only_a", "only_b"}) {
			t.Errorf("the fields one answer came without are %v", merged.Optional)
		}
	}

	if mixed := Merge(shaped(t, "m", `"text"`), shaped(t, "m", `{"a": 1}`)); mixed.Kind() != "" {
		t.Errorf("a place seen as text and as a record has the one kind %q, want none", mixed.Kind())
	}
	if Merge(nil, a) != a || Merge(a, nil) != a {
		t.Error("merging with nothing seen is the shape that was")
	}
}

// A number only ever 0 does not say whether it is whole, so it is noted apart until another number is seen there, and it does not stop a
// field of its name borrowing a kind.
func TestANumberOnlyEverZeroIsNotYetWholeOrAFraction(t *testing.T) {
	t.Parallel()

	s := shaped(t, "node.status", `{"wait": 0, "under": -0, "load": 0.0, "count": 2}`)
	for field, want := range map[string]string{"wait": Zero, "under": Zero, "load": Number, "count": Integer} {
		if got := s.Fields[field].Kind(); got != want {
			t.Errorf("%s is seen as %q, want %q", field, got, want)
		}
	}

	zero := shaped(t, "m", `0`)
	for other, want := range map[string]string{`0`: Zero, `3`: Integer, `0.02`: Number} {
		for _, merged := range []*Shape{Merge(zero, shaped(t, "m", other)), Merge(shaped(t, "m", other), zero)} {
			if merged.Kind() != want {
				t.Errorf("0 and %s is %+v, want %q", other, merged, want)
			}
		}
	}

	// a whole number noted before 0 was told apart stays whole
	var kept File
	if err := json.Unmarshal([]byte(`{"m": {"kinds": ["integer"]}}`), &kept); err != nil {
		t.Fatal(err)
	}
	if merged := Merge(kept["m"], zero); merged.Kind() != Integer {
		t.Errorf("a kept whole number and 0 is %+v, want a whole number", merged)
	}

	f := File{
		"a.get": shaped(t, "a.get", `{"size": null}`),
		"b.get": shaped(t, "b.get", `{"size": 0}`),
		"c.get": shaped(t, "c.get", `{"size": 3}`),
	}
	if got := f.Borrowed(); got["a.get"].Fields["size"].Kind() != Integer || got["b.get"].Fields["size"].Kind() != Zero {
		t.Errorf("size is %+v where it was null and %+v where it was 0, want a whole number borrowed and 0 left", got["a.get"].Fields["size"], got["b.get"].Fields["size"])
	}
}

// A server whose fields have dashes in their names is given a rule that takes a dash for no key.
func TestADashMarksAKeyUnlessTheRulesSayFieldsHaveThem(t *testing.T) {
	t.Parallel()

	const answer = `{"prune-backups": {"keep-last": 3}, "storage": "local"}`

	s, err := Rules{}.Of("GET /storage/{storage}", []byte(answer))
	if err != nil || s.Keyed == nil {
		t.Errorf("by the default rule the record is %+v, %v, want one kept by key", s, err)
	}

	s, err = Rules{NotField: DashedNotField}.Of("GET /storage/{storage}", []byte(answer))
	if err != nil || s.Keyed != nil || s.Fields["prune-backups"].Fields["keep-last"].Kind() != Integer {
		t.Errorf("with dashed fields the record is %+v, %v, want fields", s, err)
	}

	// what else marks a key still does
	s, err = Rules{NotField: DashedNotField}.Of("GET /nodes", []byte(`{"pve1.lan": {"online": true}}`))
	if err != nil || s.Keyed == nil {
		t.Errorf("a name with a dot in it is %+v, %v, want a key", s, err)
	}
}

func TestARecordKeptByKeyIsNotARecordOfFields(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]string{
		"an entity id": `{"light.kitchen": {"on": true}, "light.hall": {"on": false}}`,
		"a 32 hex id":  `{"73fcc272ef3fdda6e5e6dbd6e9e3602b": {"on": true}}`,
		"a capital":    `{"01M9C44GSAPQY3WZEH2T25T88P": {"on": true}}`,
	} {
		s := shaped(t, "m", answer)
		if s.Keyed == nil || s.Fields != nil || s.Keyed.Fields["on"].Kind() != Boolean {
			t.Errorf("%s: %+v, want a record kept by key", name, s)
		}
	}

	// a place named as kept by key is, whatever its keys look like, and even with nothing in it
	if s := shaped(t, "get_states", `[{"attributes": {"friendly_name": "x", "brightness": 3}}, {"attributes": {}}]`); s.Items.Fields["attributes"].Keyed == nil || s.Items.Fields["attributes"].Keyed.Kind() != "" {
		t.Errorf("an entity's attributes are seen as %+v", s.Items.Fields["attributes"])
	}
	if s := shaped(t, "GET /api/services", `[{"domain": "light", "services": {"turn_on": {"name": "Turn on"}}}]`); s.Items.Fields["services"].Keyed.Fields["name"].Kind() != String {
		t.Errorf("a domain's services are seen as %+v", s.Items.Fields["services"])
	}

	// a place named as a record of fields is one, though a name has a dot in it
	if s := shaped(t, "backup/info", `{"backups": [{"extra_metadata": {"instance_id": "x", "supervisor.backup_request_date": "2026-12-11T18:47:08+00:00"}}]}`); s.Fields["backups"].Items.Fields["extra_metadata"].Fields["supervisor.backup_request_date"].Kind() != Date {
		t.Errorf("what the Supervisor adds to a backup is seen as %+v", s.Fields["backups"].Items.Fields["extra_metadata"])
	}

	// seen once by field and once by key, a record is kept by key, with every value's shape
	merged := Merge(shaped(t, "m", `{"a": "x"}`), shaped(t, "m", `{"light.kitchen": "y"}`))
	if merged.Keyed == nil || merged.Keyed.Kind() != String || merged.Fields != nil {
		t.Errorf("a record seen both ways is %+v", merged)
	}

	// how many names make a list, and what a name no field has looks like, are a server's own to change
	own := Rules{KeyedAfter: 2, NotField: regexp.MustCompile(`^#`)}
	for answer, keyed := range map[string]bool{`{"a": 1, "b": 2, "c": 3}`: true, `{"a": 1, "b": 2}`: false, `{"#a": 1}`: true, `{"Light.Kitchen": 1}`: false} {
		if s, err := own.Of("m", []byte(answer)); err != nil || (s.Keyed != nil) != keyed {
			t.Errorf("%s is kept by key %t, want %t (%v)", answer, s.Keyed != nil, keyed, err)
		}
	}
}

func TestShapesAreSavedAndReadBackTheSame(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "answers.json")

	if empty, err := Load(path); err != nil || len(empty) != 0 {
		t.Fatalf("no file yet is %v, %v", empty, err)
	}

	f := File{"some.list": shaped(t, "some.list", `[{"id": "a", "labels": []}]`)}
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	before, _ := json.Marshal(f)
	after, _ := json.Marshal(back)
	if !bytes.Equal(before, after) {
		t.Errorf("saved %s and read back %s", before, after)
	}

	if _, err := rules.Of("m", []byte("{not json")); err == nil {
		t.Error("an answer that is not JSON has a shape")
	}
}

func TestAFieldOnlyEverEmptyBorrowsItsKindFromTheSameFieldElsewhere(t *testing.T) {
	t.Parallel()

	f := File{
		"one.list": shaped(t, "one.list", `[{"area_id": "kitchen", "labels": ["a"], "size": 1, "odd": "text"}]`),
		"one.get":  shaped(t, "one.get", `{"area_id": null, "labels": [], "size": null, "odd": null, "never": null}`),
		"two.get":  shaped(t, "two.get", `{"odd": 3}`),
	}
	got := f.Borrowed()["one.get"]

	if got.Fields["area_id"].Kind() != String || !got.Fields["area_id"].Null {
		t.Errorf("a field only ever null is %+v, want the text it is elsewhere and still null at times", got.Fields["area_id"])
	}
	if got.Fields["labels"].Items.Kind() != String {
		t.Errorf("a list only ever empty holds %+v, want the text it holds elsewhere", got.Fields["labels"].Items)
	}
	if got.Fields["size"].Kind() != Integer {
		t.Errorf("size is %+v, want the whole number it is elsewhere", got.Fields["size"])
	}
	// seen as text in one place and a number in another, so no one kind to borrow; and never seen as anything
	if got.Fields["odd"].Kind() != "" || got.Fields["never"].Kind() != "" {
		t.Errorf("odd = %+v and never = %+v, want both left as whatever they hold", got.Fields["odd"], got.Fields["never"])
	}

	if f["one.get"].Fields["area_id"].Kind() != "" {
		t.Error("the shapes kept were changed, where only the copy borrows")
	}
}

// A place that holds whatever it is given borrows nothing, though a field of its name elsewhere is always one kind: the value the frontend
// keeps is no more a yes or no than the value of a switch's setting is.
func TestAPlaceThatHoldsWhateverBorrowsNothing(t *testing.T) {
	t.Parallel()

	f := File{
		"frontend/get_system_data": shaped(t, "frontend/get_system_data", `{"value": null}`),
		"switch/setting":           shaped(t, "switch/setting", `{"value": true}`),
	}
	got := f.Borrowed()["frontend/get_system_data"].Fields["value"]
	if !got.Any || got.Kind() != "" {
		t.Errorf("the frontend's value is %+v, want whatever it is given", got)
	}

	// seen as text before it was known to hold whatever, and as a record after: whatever
	merged := Merge(&Shape{Kinds: []string{String}}, shaped(t, "manifest/list", `[{"zeroconf": [{"type": "_http._tcp.local."}]}]`).Items.Fields["zeroconf"].Items)
	if !merged.Any || merged.Kind() != "" || merged.Fields != nil {
		t.Errorf("a way to find devices is %+v, want whatever it is given", merged)
	}

	// an answer as a whole may hold whatever, and a method beside it is still noted
	if s := shaped(t, "supervisor/api", `{"name": "Tools Suite App", "state": "started"}`); !s.Any || s.Fields != nil {
		t.Errorf("an answer of the Supervisor = %+v, want it holding anything", s)
	}
	if s := shaped(t, "supervisor/ingress/session", `{"session": "abc"}`); s.Any || s.Fields["session"].Kind() != String {
		t.Errorf("an answer of a method beside it = %+v, want its fields noted", s)
	}
}

func TestWhatAnIntegrationKeepsOfItsOwnIsNoKindHoweverAlikeTheOnesSeen(t *testing.T) {
	t.Parallel()

	s := shaped(t, "config/entity_registry/get", `{"capabilities": {"min": 1, "max": 2}, "options": {"light": {"on": true}}, "name": "x"}`)

	if got := s.Fields["capabilities"]; got.Keyed == nil || got.Keyed.Kind() != "" {
		t.Errorf("capabilities = %+v, want kept by key and holding anything", got)
	}
	if got := s.Fields["options"].Keyed; got == nil || got.Keyed == nil || got.Keyed.Kind() != "" {
		t.Errorf("an integration's options = %+v, want kept by key and holding anything", got)
	}
	if s.Fields["name"].Kind() != String {
		t.Error("a field beside them is still the kind it was seen as")
	}
}

func TestATextThatIsADateEveryTimeIsADateAndOnceNotIsText(t *testing.T) {
	t.Parallel()

	always := Merge(shaped(t, "some.get", `{"at": "2026-12-08T03:07:38.448123+00:00"}`), shaped(t, "some.get", `{"at": "2026-12-08T03:07:38Z"}`))
	if got := always.Fields["at"].Kind(); got != Date {
		t.Errorf("a date with and without a fraction is seen as %q, want a date", got)
	}

	once := Merge(always, shaped(t, "some.get", `{"at": "unknown"}`))
	if got := once.Fields["at"].Kind(); got != String {
		t.Errorf("a date that was once another text is seen as %q, want text", got)
	}

	// no zone, so no moment in time: text
	if got := shaped(t, "some.get", `{"at": "2026-12-08T03:07:38"}`).Fields["at"].Kind(); got != String {
		t.Errorf("a date with no zone is seen as %q, want text", got)
	}

	// a server that writes its dates its own way says how
	own := Rules{Dates: []string{"2006-01-02 15:04:05"}}
	if s, err := own.Of("m", []byte(`{"at": "2026-12-08 03:07:38"}`)); err != nil || s.Fields["at"].Kind() != Date {
		t.Errorf("a date in the server's own layout is seen as %+v (%v), want a date", s, err)
	}
}

// A record answered at several places is one shape at all of them, under one name: a field empty in one answer and set in another may be
// empty in both, and a list only ever seen empty holds the record all the same.
func TestARecordSeveralPlacesAnswerIsOneShapeAtEachOfThem(t *testing.T) {
	t.Parallel()

	f := File{
		"thing/create":  shaped(t, "thing/create", `{"id": "a", "icon": null}`),
		"thing/update":  shaped(t, "thing/update", `{"id": "a", "icon": "mdi:x", "floor": "up"}`),
		"thing/list":    shaped(t, "thing/list", `[]`),
		"thing/wrapped": shaped(t, "thing/wrapped", `{"found": null}`),
		"thing/camel":   shaped(t, "thing/camel", `{"bestThing": {"id": "c", "icon": null}}`),
		"thing/by_key":  shaped(t, "thing/by_key", `{"count": 1}`),
		// a web address has a space and braces of its own
		"GET /api/things/{thing_id}": shaped(t, "GET /api/things/{thing_id}", `{"id": "b", "icon": null}`),
	}
	places := []string{"thing/create", "thing/update", "thing/list []", "thing/wrapped .found", "thing/camel .bestThing", "thing/by_key .things{}", "GET /api/things/{thing_id}"}
	if err := f.Joined(map[string][]string{"Thing": places}); err != nil {
		t.Fatal(err)
	}

	for _, place := range places {
		s := f.at(place)
		if s == nil || s.Record != "Thing" || s.Kind() != Object {
			t.Fatalf("%s is not the record: %+v", place, s)
		}
		if icon := s.Fields["icon"]; icon == nil || icon.Kind() != String || !icon.Null {
			t.Errorf("%s: icon is %+v, want text that may be null", place, icon)
		}
		if !reflect.DeepEqual(s.Optional, []string{"floor"}) {
			t.Errorf("%s: optional fields are %v, want floor alone", place, s.Optional)
		}
	}

	// whether the place itself may be empty is the place's own, and what else an answer holds is kept
	if !f.at("thing/wrapped .found").Null || f.at("thing/create").Null {
		t.Error("a place's own emptiness was not kept apart")
	}
	if f["thing/list"].Kind() != Array || f["thing/by_key"].Fields["count"].Kind() != Integer {
		t.Errorf("what holds the record changed: %+v, %+v", f["thing/list"], f["thing/by_key"])
	}

	// the name is for the document and is not kept in the file
	if data, err := json.Marshal(f["thing/create"]); err != nil || bytes.Contains(data, []byte("Thing")) {
		t.Errorf("the record's name is kept in the file: %s, %v", data, err)
	}
}

// A folder holds folders of its own, so joining it with the place inside it is a record that holds itself; borrowing keeps that rather than
// going round it for ever.
func TestARecordThatHoldsItselfIsBorrowedOnce(t *testing.T) {
	t.Parallel()

	f := File{"folder/list": shaped(t, "folder/list", `[{"name": "a", "size": null, "children": [{"name": "b", "size": 2, "children": []}]}]`)}
	if err := f.Joined(map[string][]string{"Folder": {"folder/list []", "folder/list [].children[]"}}); err != nil {
		t.Fatal(err)
	}

	folder := f.Borrowed()["folder/list"].Items
	if folder == nil || folder.Record != "Folder" || folder.Fields["children"].Items == nil || folder.Fields["children"].Items.Record != "Folder" {
		t.Fatalf("the folder does not hold folders: %+v", folder)
	}
	if inner := folder.Fields["children"].Items; inner.Fields["children"].Items != inner {
		t.Error("the folder inside is not the same record all the way down")
	}
	if size := folder.Fields["size"]; size.Kind() != Integer || !size.Null {
		t.Errorf("size is %+v, want a number that may be null", size)
	}
}

func TestARecordIsNotJoinedByHalves(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		f      File
		places []string
	}{
		"a place never answered":         {File{"thing/create": shaped(t, "thing/create", `{"id": "a"}`)}, []string{"thing/create", "thing/update"}},
		"a place that is no place":       {File{"thing/create": shaped(t, "thing/create", `{"id": "a"}`)}, []string{"thing/create", "thing/create [x]"}},
		"nothing answered a record":      {File{"thing/list": shaped(t, "thing/list", `[]`), "thing/other": shaped(t, "thing/other", `[]`)}, []string{"thing/list []", "thing/other []"}},
		"what was answered is no record": {File{"thing/create": shaped(t, "thing/create", `"text"`), "thing/update": shaped(t, "thing/update", `"text"`)}, []string{"thing/create", "thing/update"}},
	} {
		if err := c.f.Joined(map[string][]string{"Thing": c.places}); err == nil {
			t.Errorf("%s: joined without an error", name)
		}
	}
}

// Notes taken from many calls at once merge into the file, which keeps what it held; a run that heard an answer it could not read saves nothing.
func TestNotesMergeIntoTheFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "answers.json")
	if err := (File{"old.get": shaped(t, "old.get", `{"name": "x"}`)}).Save(path); err != nil {
		t.Fatal(err)
	}

	notes := &Notes{Rules: rules}
	var wg sync.WaitGroup
	for _, answer := range []string{`{"name": null, "size": 1}`, `{"name": "y", "size": 2}`, ``, `  `} {
		wg.Go(func() { notes.Note("old.get", []byte(answer)) })
	}
	wg.Go(func() { notes.Note("new.list", []byte(`[{"id": "a"}]`)) })
	wg.Go(func() { notes.NoteFile("GET /api/camera_proxy/{entity_id}") })
	wg.Wait()

	if err := notes.Save(path); err != nil {
		t.Fatal(err)
	}
	kept, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if old := kept["old.get"]; old.Fields["name"].Kind() != String || !old.Fields["name"].Null || old.Fields["size"].Kind() != Integer || !reflect.DeepEqual(old.Optional, []string{"size"}) {
		t.Errorf("old.get is %+v, want what the file held merged with what was heard", old)
	}
	if kept["new.list"].Items.Fields["id"].Kind() != String || kept["GET /api/camera_proxy/{entity_id}"].Kind() != NotJSON {
		t.Errorf("what was heard for the first time is %+v and %+v", kept["new.list"], kept["GET /api/camera_proxy/{entity_id}"])
	}
	if len(notes.Seen()) != 3 {
		t.Errorf("seen %v, want three places", notes.Seen())
	}

	broken := &Notes{}
	broken.Note("m", []byte(`{"cut off`))
	if err := broken.Save(path); err == nil {
		t.Error("a run that heard an answer it could not read saved what it heard")
	}

	// a run told it failed saves nothing either
	told := &Notes{}
	told.Note("m", []byte(`{}`))
	told.Fail(errors.New("an answer at an address the document does not have"))
	if err := told.Save(path); err == nil || !strings.Contains(err.Error(), "does not have") {
		t.Errorf("a failed run saved = %v", err)
	}
}
