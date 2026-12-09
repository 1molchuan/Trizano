// Modified for Trizano (2026-12-09) from github.com/Licoy/huncrow
// internal/snippets/variables.go (v0.6.0, commit 9d6b5c0, AGPL-3.0): the host
// path styles became slash paths, which are the node's, and the random readers
// do not hide their errors.

package snippets

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"path"
	"strconv"
	"strings"
	"time"
)

// Vars supplies the editor context for Expand. Paths have forward slashes,
// as the node gives them.
type Vars struct {
	FilePath      string
	WorkspaceRoot string
	CurrentLine   string
	CurrentWord   string
	LineIndex     int
	SelectedText  string
	Clipboard     string
	LineComment   string
	BlockComment  [2]string
	// Now is the clock the date variables read, and Rand the source of the
	// random ones, both set by the caller so that a test can fix them.
	Now  time.Time
	Rand io.Reader
}

var variableValue = map[string]func(Vars) string{
	"TM_SELECTED_TEXT":         func(v Vars) string { return v.SelectedText },
	"SELECTION":                func(v Vars) string { return v.SelectedText },
	"TM_CURRENT_LINE":          func(v Vars) string { return v.CurrentLine },
	"TM_CURRENT_WORD":          func(v Vars) string { return v.CurrentWord },
	"TM_LINE_INDEX":            func(v Vars) string { return strconv.Itoa(v.LineIndex) },
	"TM_LINE_NUMBER":           func(v Vars) string { return strconv.Itoa(v.LineIndex + 1) },
	"TM_FILENAME":              func(v Vars) string { return base(v.FilePath) },
	"TM_FILENAME_BASE":         fileStem,
	"TM_DIRECTORY":             fileDirectory,
	"TM_FILEPATH":              func(v Vars) string { return v.FilePath },
	"RELATIVE_FILEPATH":        relativeFile,
	"WORKSPACE_NAME":           func(v Vars) string { return base(v.WorkspaceRoot) },
	"WORKSPACE_FOLDER":         func(v Vars) string { return v.WorkspaceRoot },
	"CLIPBOARD":                func(v Vars) string { return v.Clipboard },
	"CURRENT_YEAR":             timeValue("2006"),
	"CURRENT_YEAR_SHORT":       timeValue("06"),
	"CURRENT_MONTH":            timeValue("01"),
	"CURRENT_MONTH_NAME":       timeValue("January"),
	"CURRENT_MONTH_NAME_SHORT": timeValue("Jan"),
	"CURRENT_DATE":             timeValue("02"),
	"CURRENT_DAY_NAME":         timeValue("Monday"),
	"CURRENT_DAY_NAME_SHORT":   timeValue("Mon"),
	"CURRENT_HOUR":             timeValue("15"),
	"CURRENT_MINUTE":           timeValue("04"),
	"CURRENT_SECOND":           timeValue("05"),
	"CURRENT_SECONDS_UNIX":     func(v Vars) string { return strconv.FormatInt(v.Now.Unix(), 10) },
	"CURRENT_TIMEZONE_OFFSET":  timeValue("-07:00"),
	"RANDOM":                   decimalRandom,
	"RANDOM_HEX":               hexRandom,
	"UUID":                     uuidRandom,
	"LINE_COMMENT":             func(v Vars) string { return v.LineComment },
	"BLOCK_COMMENT_START":      func(v Vars) string { return v.BlockComment[0] },
	"BLOCK_COMMENT_END":        func(v Vars) string { return v.BlockComment[1] },
}

// base is the last element of a path, "" for none.
func base(p string) string {
	if p == "" {
		return ""
	}
	return path.Base(p)
}

func fileStem(v Vars) string {
	name := base(v.FilePath)
	if dot := strings.LastIndexByte(name, '.'); dot > 0 {
		return name[:dot]
	}
	return name
}

func fileDirectory(v Vars) string {
	if v.FilePath == "" {
		return ""
	}
	return path.Dir(v.FilePath)
}

// relativeFile is the file's path from the workspace, its name for a file
// outside it.
func relativeFile(v Vars) string {
	if v.WorkspaceRoot != "" {
		if rel, ok := strings.CutPrefix(v.FilePath, v.WorkspaceRoot+"/"); ok {
			return rel
		}
	}
	return base(v.FilePath)
}

func timeValue(layout string) func(Vars) string {
	return func(v Vars) string { return v.Now.Format(layout) }
}

func decimalRandom(v Vars) string {
	n, err := rand.Int(v.Rand, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func hexRandom(v Vars) string {
	var b [3]byte
	if _, err := io.ReadFull(v.Rand, b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func uuidRandom(v Vars) string {
	var b [16]byte
	if _, err := io.ReadFull(v.Rand, b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
