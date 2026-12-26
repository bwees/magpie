package app

import (
	"encoding/json/v2"
	"reflect"
	"strings"
	"testing"
)

func TestEachMessageCanBeALiveEvent(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range Messages() {
		if _, err := json.Marshal(m); err != nil {
			t.Errorf("%T: %v", m, err)
		}
		if _, name, _ := strings.Cut(m.Type(), "."); name != reflect.TypeOf(m).Name() {
			t.Errorf("%T has the type %q", m, m.Type())
		}
		if seen[m.Type()] {
			t.Errorf("%s is in the list two times", m.Type())
		}
		seen[m.Type()] = true
	}
}
