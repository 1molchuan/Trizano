package proc

import (
	"strings"
	"testing"
)

// Windows compares environment names ignoring case: "-TRIZANO_PROBE" takes
// out Trizano_Probe.
func TestWindowsEnvScrubIgnoresCase(t *testing.T) {
	t.Setenv("Trizano_Probe", "kept")
	p, err := StartWithEnv(t.TempDir(), []string{"-TRIZANO_PROBE", "TRIZANO_ADDED=yes"}, "cmd.exe", "/c", "set")
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	if err := p.ReadLines(func(line []byte) error {
		env = append(env, strings.ToUpper(strings.TrimSpace(string(line))))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "TRIZANO_PROBE=") || !strings.Contains(joined, "TRIZANO_ADDED=YES") {
		t.Errorf("environment:\n%s", joined)
	}
}
