package sweep

import (
	"reflect"
	"strings"
	"testing"
)

// A record given as text is read only as a date, so one that is not a date says to give the record itself.
func TestSetValueRecordFromText(t *testing.T) {
	t.Parallel()

	type device struct {
		Name string `json:"name"`
	}
	var d device
	err := setValue(reflect.ValueOf(&d).Elem(), "kitchen")
	if err == nil || !strings.Contains(err.Error(), `cannot set sweep.device from "kitchen", as text sets only a date: give the case a sweep.device itself`) {
		t.Errorf("err = %v", err)
	}

	if err := setValue(reflect.ValueOf(&d).Elem(), device{Name: "kitchen"}); err != nil || d.Name != "kitchen" {
		t.Errorf("given the record itself: %v, %+v", err, d)
	}
}
