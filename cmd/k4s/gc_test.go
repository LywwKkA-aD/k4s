package main

import "testing"

func TestGCTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		want    int
		wantSet bool
	}{
		{name: "unset", env: map[string]string{}, want: idleGCPercent, wantSet: true},
		{name: "a number", env: map[string]string{"GOGC": "200"}},
		{name: "off", env: map[string]string{"GOGC": "off"}},
		{name: "set but empty", env: map[string]string{"GOGC": ""}},
		{name: "other variables only", env: map[string]string{"GOMEMLIMIT": "64MiB"}, want: idleGCPercent, wantSet: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lookup := func(k string) (string, bool) {
				v, ok := tt.env[k]
				return v, ok
			}
			got, set := gcTarget(lookup)
			if got != tt.want || set != tt.wantSet {
				t.Errorf("gcTarget() = %d, %v; want %d, %v", got, set, tt.want, tt.wantSet)
			}
		})
	}
}
