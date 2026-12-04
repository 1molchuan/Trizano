package terminal

import (
	"testing"

	"connectrpc.com/connect/v2"
)

func TestExpandScriptCommand(t *testing.T) {
	wsDir := "/work/bob's repo"
	relFile := "src/my dir/it's test.py"
	tmpl := "ws=${workspaceFolder} file=${file} rel=${relativeFile} dir=${fileDirname} base=${fileBasenameNoExtension} line=${lineNumber}"

	gotPOSIX, err := ExpandScriptCommand(tmpl, wsDir, relFile, 42, ShellPOSIX)
	if err != nil {
		t.Fatalf("POSIX expand: %v", err)
	}
	wantPOSIX := `ws='/work/bob'"'"'s repo' file='/work/bob'"'"'s repo/src/my dir/it'"'"'s test.py' rel='src/my dir/it'"'"'s test.py' dir='/work/bob'"'"'s repo/src/my dir' base='it'"'"'s test' line=42`
	if gotPOSIX != wantPOSIX {
		t.Errorf("POSIX =\n  %s\nwant\n  %s", gotPOSIX, wantPOSIX)
	}

	gotPS, err := ExpandScriptCommand(tmpl, wsDir, relFile, 42, ShellPowerShell)
	if err != nil {
		t.Fatalf("PowerShell expand: %v", err)
	}
	wantPS := `ws='/work/bob''s repo' file='/work/bob''s repo/src/my dir/it''s test.py' rel='src/my dir/it''s test.py' dir='/work/bob''s repo/src/my dir' base='it''s test' line=42`
	if gotPS != wantPS {
		t.Errorf("PowerShell =\n  %s\nwant\n  %s", gotPS, wantPS)
	}

	// Workspace-only variable works without a file.
	gotWS, err := ExpandScriptCommand("cd ${workspaceFolder} && ls", wsDir, "", 0, ShellPOSIX)
	if err != nil {
		t.Fatalf("workspace-only expand: %v", err)
	}
	if gotWS != `cd '/work/bob'"'"'s repo' && ls` {
		t.Errorf("workspace-only = %s", gotWS)
	}

	// File variables without a file return INVALID_ARGUMENT.
	for _, cmd := range []string{
		"python3 ${file}",
		"echo ${relativeFile}",
		"cd ${fileDirname}",
		"echo ${fileBasenameNoExtension}",
		"pytest -k line:${lineNumber}",
	} {
		if _, err := ExpandScriptCommand(cmd, wsDir, "", 0, ShellPOSIX); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("ExpandScriptCommand(%q) without file: err = %v, want InvalidArgument", cmd, err)
		}
	}
}
