package controller

import "testing"

func TestAuthVersionValueSupportsLegacyAndCurrentSessions(t *testing.T) {
	for _, test := range []struct {
		name  string
		value interface{}
		want  int64
	}{
		{name: "legacy session without version"},
		{name: "current zero version", value: int64(0), want: 0},
		{name: "current nonzero version", value: int64(4), want: 4},
		{name: "integer version", value: 4, want: 4},
		{name: "invalid version", value: "4", want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := authVersionValue(test.value); got != test.want {
				t.Fatalf("authVersionValue(%v) = %d, want %d", test.value, got, test.want)
			}
		})
	}
}
