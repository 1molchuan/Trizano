package nodes

import "testing"

func TestPlatform(t *testing.T) {
	cases := map[string][2]string{
		"Linux x86_64\n": {"linux", "amd64"},
		"Linux aarch64":  {"linux", "arm64"},
		"Darwin arm64\n": {"darwin", "arm64"},
		"Darwin x86_64":  {"darwin", "amd64"},
	}
	for uname, want := range cases {
		goos, goarch, err := platform(uname)
		if err != nil || goos != want[0] || goarch != want[1] {
			t.Errorf("platform(%q) = %s %s %v, want %v", uname, goos, goarch, err, want)
		}
	}
	for _, uname := range []string{"FreeBSD amd64", "Linux riscv64", "garbage"} {
		if _, _, err := platform(uname); err == nil {
			t.Errorf("platform(%q) accepted", uname)
		}
	}
}
