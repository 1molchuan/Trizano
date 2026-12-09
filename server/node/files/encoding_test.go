package files

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// sample is a file of one encoding, its bytes made by the library's own
// encoder, not by this package's.
type sample struct {
	name, text, enc string
	bytes           []byte
}

func samples(t *testing.T) []sample {
	t.Helper()
	enc := func(e encoding.Encoding, text string) []byte {
		b, err := e.NewEncoder().Bytes([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	const zh = "这是一个用于测试的中文文件，包含常用汉字，每一行都不太短。\n第二行也有中文。\n"
	const tw = "這是一個用於測試的繁體中文檔案，包含常用漢字，每一行都不太短。\n第二行也有中文。\n"
	const ja = "これは日本語のテスト用ファイルです。漢字も含みます。\nふたつめの行もあります。\n"
	const la = "Café crème brûlée, naïve façade, año.\nSecond line.\n"
	const mixed = "héllo 中文 ✓\nline two\n"
	return []sample{
		{"utf8.txt", mixed, UTF8, []byte(mixed)},
		{"utf8bom.txt", mixed, UTF8BOM, append([]byte(utf8Signature), mixed...)},
		{"utf16le.txt", mixed, UTF16LE, append([]byte(utf16LESignature), enc(unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), mixed)...)},
		{"utf16be.txt", mixed, UTF16BE, append([]byte(utf16BESignature), enc(unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM), mixed)...)},
		{"gbk.txt", zh, GB18030, enc(simplifiedchinese.GBK, zh)},
		{"big5.txt", tw, Big5, enc(traditionalchinese.Big5, tw)},
		{"sjis.txt", ja, ShiftJIS, enc(japanese.ShiftJIS, ja)},
		{"latin1.txt", la, Latin1, enc(charmap.ISO8859_1, la)},
	}
}

func put(t *testing.T, dir string, ss []sample) {
	t.Helper()
	for _, s := range ss {
		if err := os.WriteFile(filepath.Join(dir, s.name), s.bytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func disk(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReadEncodings(t *testing.T) {
	dir := t.TempDir()
	ss := samples(t)
	put(t, dir, ss)
	for _, s := range ss {
		res, err := Read(dir, s.name, "")
		if err != nil {
			t.Fatal(err)
		}
		if res.Binary || res.Encoding != s.enc || res.Lossy || res.Text != s.text || res.Sha256 != SHA256(s.bytes) {
			t.Errorf("%s: binary %v encoding %q lossy %v sha ok %v text %.20q", s.name, res.Binary, res.Encoding, res.Lossy, res.Sha256 == SHA256(s.bytes), res.Text)
		}
	}
}

func TestReadWithEncoding(t *testing.T) {
	dir := t.TempDir()
	ss := samples(t)
	put(t, dir, ss)
	// Reopened as what it is not, the text is another and the bytes that
	// do not fit are said to be lost.
	res, err := Read(dir, "gbk.txt", Big5)
	if err != nil {
		t.Fatal(err)
	}
	if res.Encoding != Big5 || res.Text == ss[4].text {
		t.Errorf("gbk.txt as big5: %q %.20q", res.Encoding, res.Text)
	}
	res, err = Read(dir, "gbk.txt", UTF8)
	if err != nil {
		t.Fatal(err)
	}
	if res.Encoding != UTF8 || !res.Lossy || !strings.Contains(res.Text, "�") {
		t.Errorf("gbk.txt as utf-8: %q lossy %v", res.Encoding, res.Lossy)
	}
	// The right encoding again gives the text back.
	if res, err = Read(dir, "gbk.txt", GB18030); err != nil || res.Text != ss[4].text || res.Lossy {
		t.Errorf("gbk.txt as gb18030: %v %.20q lossy %v", err, res.Text, res.Lossy)
	}
	if _, err = Read(dir, "gbk.txt", "gbk"); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("unknown encoding: %v", err)
	}
}

// What is read and written back as it is leaves the bytes on disk as they were.
func TestWriteKeepsEncoding(t *testing.T) {
	dir := t.TempDir()
	ss := samples(t)
	put(t, dir, ss)
	for _, s := range ss {
		res, err := Read(dir, s.name, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := Write(dir, s.name, res.Text, "", res.Sha256, false); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got := disk(t, dir, s.name); !bytes.Equal(got, s.bytes) {
			t.Errorf("%s: %q written back as %q", s.name, s.bytes, got)
		}
	}
	// An edit keeps the encoding too.
	res, _ := Read(dir, "gbk.txt", "")
	if _, _, err := Write(dir, "gbk.txt", "新的内容\n", "", res.Sha256, false); err != nil {
		t.Fatal(err)
	}
	if got, want := disk(t, dir, "gbk.txt"), []byte("\xd0\xc2\xb5\xc4\xc4\xda\xc8\xdd\n"); !bytes.Equal(got, want) {
		t.Errorf("edited gbk.txt = %q", got)
	}
}

func TestWriteWithEncoding(t *testing.T) {
	dir := t.TempDir()
	// A new file is UTF-8 unless told.
	if _, _, err := Write(dir, "new.txt", "中", "", "", false); err != nil {
		t.Fatal(err)
	}
	if got := disk(t, dir, "new.txt"); string(got) != "中" {
		t.Errorf("new.txt = %q", got)
	}
	for _, tc := range []struct {
		enc  string
		want string
	}{
		{GB18030, "\xd6\xd0"},
		{Big5, "\xa4\xa4"},
		{ShiftJIS, "\x92\x86"},
		{UTF16LE, "\xff\xfe\x2d\x4e"},
		{UTF16BE, "\xfe\xff\x4e\x2d"},
		{UTF8BOM, "\xef\xbb\xbf中"},
	} {
		// Over a file in another encoding, which it converts.
		res, err := Read(dir, "new.txt", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := Write(dir, "new.txt", "中", tc.enc, res.Sha256, false); err != nil {
			t.Fatalf("%s: %v", tc.enc, err)
		}
		if got := disk(t, dir, "new.txt"); string(got) != tc.want {
			t.Errorf("%s: %q, want %q", tc.enc, got, tc.want)
		}
		if _, _, err := Write(dir, "new.txt", "中", UTF8, "", true); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWriteUnrepresentable(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, samples(t)[:1])
	before := disk(t, dir, "utf8.txt")
	res, _ := Read(dir, "utf8.txt", "")
	_, _, err := Write(dir, "utf8.txt", "abc\n你好 é", Latin1, res.Sha256, false)
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "你") || !strings.Contains(err.Error(), "第 2 行第 1 列") {
		t.Errorf("error = %v", err)
	}
	if !bytes.Equal(disk(t, dir, "utf8.txt"), before) {
		t.Error("the file changed")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("%d entries", len(entries))
	}
}

func TestSearchContentEncodings(t *testing.T) {
	dir := t.TempDir()
	ss := samples(t)
	put(t, dir, ss)
	var x Index
	for _, tc := range []struct{ query, file string }{
		{"中文文件", "gbk.txt"},
		{"繁體中文", "big5.txt"},
		{"日本語", "sjis.txt"},
		{"中文 ✓", "utf16le.txt"},
		{"中文 ✓", "utf16be.txt"},
		{"crème", "latin1.txt"},
	} {
		res, err := x.SearchContent(context.Background(), dir, GrepOptions{Query: tc.query})
		if err != nil {
			t.Fatal(err)
		}
		if got := matchPaths(res); len(got) < 1 || got[0] != tc.file && !strings.Contains(strings.Join(got, ","), tc.file) {
			t.Errorf("%q found in %v, want %s", tc.query, got, tc.file)
			continue
		}
		for _, g := range res.Files {
			if g.Path == tc.file && !strings.Contains(g.Matches[0].Text, tc.query[:3]) {
				t.Errorf("%s: line %q", tc.file, g.Matches[0].Text)
			}
		}
	}
}
