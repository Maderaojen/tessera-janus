package platform

import "testing"

func TestMatchSelection(t *testing.T) {
	items := []string{"work-old", "work", "home"}
	for query, want := range map[string]string{"work": "work", "wo": "work-old", "om": "home", "": "", "x": ""} {
		if got, ok := MatchSelection(query, items); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v", query, got, ok)
		}
	}
}
