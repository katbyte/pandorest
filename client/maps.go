package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// ToMap is a record as a map of the names its JSON gives its values, for a caller that names them one at a time, as a tool that edits a
// setting by name does. FromMap puts it back.
func ToMap(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%T is not a record: %w", v, err)
	}

	return out, nil
}

// FromMap is a record made of a map by the names its JSON gives its values. A name the record does not have, or a value of the wrong kind,
// is an error listing the names it has, so a typo cannot quietly change nothing.
func FromMap[T any](values map[string]any) (T, error) {
	var v T
	raw, err := json.Marshal(values)
	if err != nil {
		return v, err
	}

	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, fmt.Errorf("%w (it has: %s)", err, strings.Join(Names[T](), ", "))
	}

	return v, nil
}

// Names are the names a record's JSON gives its values, sorted: every one FromMap takes. A type that is not a record has none.
func Names[T any]() []string {
	t := reflect.TypeFor[T]()
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}

	seen := map[string]bool{}
	jsonNames(t, seen)

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// jsonNames adds the names a struct's JSON gives its values to seen, taking in those of a struct embedded without a name of its own.
func jsonNames(t reflect.Type, seen map[string]bool) {
	for f := range t.Fields() {
		tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		inner := f.Type
		if inner.Kind() == reflect.Pointer {
			inner = inner.Elem()
		}

		switch {
		case tag == "-":
		case f.Anonymous && tag == "" && inner.Kind() == reflect.Struct:
			jsonNames(inner, seen)
		case !f.IsExported():
		case tag != "":
			seen[tag] = true
		default:
			seen[f.Name] = true
		}
	}
}
