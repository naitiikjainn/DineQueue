package queue

import (
	"strings"
	"testing"
)

func TestArrivalValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		size int
		key  string
		want bool
	}{
		{"Sana", 1, "", true},
		{strings.Repeat("李", 60), 12, "k", true},
		{"   ", 2, "", false},
		{"A\x00B", 2, "", false},
		{"A", 0, "", false},
		{"A", 13, "", false},
		{strings.Repeat("a", 61), 2, "", false},
		{"A", 2, strings.Repeat("k", 129), false},
	} {
		if (Arrival{tc.name, tc.size}).valid(tc.key) != tc.want {
			t.Errorf("unexpected validation for %+v", tc)
		}
	}
}
