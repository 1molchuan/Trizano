package version

import "testing"

func TestIsRelease(t *testing.T) {
	tests := []struct {
		v    string
		want bool
	}{
		{"0.0.0", true},
		{"0.5.14", true},
		{"1.10.200", true},
		{"0.0.0-dev", false},
		{"0.5.14-dev", false},
		{"0.5.14-rc1", false},
		{"0.5.14+meta", false},
		{"v0.5.14", false},
		{"0.5", false},
		{"0.5.14.1", false},
		{"", false},
		{" 0.5.14", false},
		{"0.5.14 ", false},
		{"0.-5.14", false},
	}
	for _, tc := range tests {
		if got := IsRelease(tc.v); got != tc.want {
			t.Errorf("IsRelease(%q) = %v, want %v", tc.v, got, tc.want)
		}
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.5.14", "0.5.14", 0},
		{"0.5.14", "0.5.15", -1},
		{"0.5.15", "0.5.14", 1},
		{"0.5.9", "0.5.10", -1},
		{"0.6.0", "0.5.99", 1},
		{"1.0.0", "0.99.99", 1},
		{"2.0.0", "10.0.0", -1},
	}
	for _, tc := range tests {
		if got := Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
