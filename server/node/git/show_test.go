package git

import "testing"

func TestReadFile(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"f.txt": "head\n", "bin": "\xff\xfe"})
	write(t, dir, "f.txt", "staged\n")
	gitT(t, dir, "add", "f.txt")
	write(t, dir, "f.txt", "disk\n")
	write(t, dir, "new.txt", "new\n")

	for _, c := range []struct {
		path, rev, text string
		exists, binary  bool
	}{
		{"f.txt", "", "staged\n", true, false},
		{"f.txt", "HEAD", "head\n", true, false},
		{"new.txt", "", "", false, false},
		{"new.txt", "HEAD", "", false, false},
		{"bin", "HEAD", "", true, true},
	} {
		resp, err := ReadFile(ctx, dir, c.path, c.rev)
		if err != nil {
			t.Fatalf("%s@%q: %v", c.path, c.rev, err)
		}
		if resp.Text != c.text || resp.Exists != c.exists || resp.Binary != c.binary {
			t.Errorf("%s@%q = %+v", c.path, c.rev, resp)
		}
	}
}
