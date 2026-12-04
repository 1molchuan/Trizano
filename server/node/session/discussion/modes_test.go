package discussion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadModesPrecedence(t *testing.T) {
	nodeRoot := t.TempDir()
	wsDir := t.TempDir()

	validScript := `
load("@molchuan//discussion.star", "all_pass", "can_stop")

def run(room):
    room.stage("讨论")
    room.ask(room.participants, "发言")

def finale(room):
    room.stage("总结")
    room.ask(room.chair, "汇总", see = "all")
`
	wsScript := `
def run(room):
    # workspace override marker
    room.stage("仓库阶段")
    room.ask(room.participants, "发言")
`

	writeTestFile(t, filepath.Join(nodeRoot, "modes", "u.star"), validScript)
	writeTestFile(t, filepath.Join(nodeRoot, ManifestFilename), `{
  // JSONC comment + trailing comma
  "$schema": "https://example.invalid/discussion-modes.schema.json",
  "modes": [
    {
      "id": "committee",
      "title": "用户圆桌",
      "script": "modes/u.star",
      "roles": [{ "id": "member", "label": "成员", "minCount": 2, "maxCount": 6 }],
      "defaults": { "maxRounds": 3 },
    },
    {
      "id": "oxford",
      "title": "用户辩论",
      "script": "modes/u.star",
      "roles": [{ "id": "member", "label": "成员", "minCount": 2 }],
      "defaults": { "maxRounds": 3 },
    },
    {
      "id": "custom-u",
      "title": "用户自定义",
      "script": "modes/u.star",
      "roles": [{ "id": "member", "label": "成员", "minCount": 2 }],
      "defaults": { "maxRounds": 3 },
    },
  ],
}`)

	writeTestFile(t, filepath.Join(wsDir, ".molchuan", "modes", "w.star"), wsScript)
	writeTestFile(t, filepath.Join(wsDir, ".molchuan", ManifestFilename), `{
  "modes": [
    {
      "id": "oxford",
      "title": "仓库辩论",
      "script": "modes/w.star",
      "roles": [{ "id": "debater", "label": "辩手", "minCount": 2 }],
      "defaults": { "maxRounds": 3 },
    },
    {
      "id": "custom-w",
      "title": "仓库自定义",
      "script": "modes/w.star",
      "roles": [{ "id": "member", "label": "成员", "minCount": 2 }],
      "defaults": { "maxRounds": 3 },
    },
  ]
}`)

	infos := LoadModes(nodeRoot, wsDir)
	byID := make(map[string]*nodev1.DiscussionModeInfo, len(infos))
	for _, info := range infos {
		if info.Error != "" {
			t.Fatalf("unexpected error for %q: %s", info.GetMode().GetId(), info.Error)
		}
		byID[info.Mode.Id] = info
	}

	checks := []struct {
		id     string
		source string
		title  string
	}{
		{"committee", "user", "用户圆桌"},
		{"oxford", "workspace", "仓库辩论"},
		{"review", "builtin", "方案评审"},
		{"custom-u", "user", "用户自定义"},
		{"custom-w", "workspace", "仓库自定义"},
	}
	for _, want := range checks {
		got := byID[want.id]
		if got == nil {
			t.Fatalf("missing mode %q", want.id)
		}
		if got.Source != want.source || got.Mode.Title != want.title {
			t.Errorf("mode %q = (%s, %q), want (%s, %q)", want.id, got.Source, got.Mode.Title, want.source, want.title)
		}
		if got.Mode.ScriptSource != "" {
			t.Errorf("LoadModes should not populate script_source for %q", want.id)
		}
	}

	snap, err := ResolveMode(infos, "oxford")
	if err != nil {
		t.Fatalf("ResolveMode(oxford): %v", err)
	}
	if !strings.Contains(snap.ScriptSource, "workspace override marker") {
		t.Fatalf("resolved snapshot did not contain workspace script source: %q", snap.ScriptSource)
	}
}

func TestLoadModesCheckErrors(t *testing.T) {
	const okScript = "def run(room):\n    pass\n"

	cases := []struct {
		name         string
		manifest     string
		scripts      map[string]string
		wantID       string
		wantSubstr   string
		checkSibling bool
	}{
		{
			name:       "jsonc syntax error",
			manifest:   `{ "modes": [ { "id": "bad" `,
			wantID:     "",
			wantSubstr: "JSONC",
		},
		{
			name:       "unknown top-level key",
			manifest:   `{ "modes": [], "extra": 1 }`,
			wantID:     "",
			wantSubstr: "未知的顶层字段",
		},
		{
			name: "unknown mode field",
			manifest: `{ "modes": [
				{ "id": "ok-sib", "title": "好模式", "script": "ok.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} },
				{ "id": "bad-field", "title": "坏字段", "script": "ok.star", "bogus": 1, "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:      map[string]string{"ok.star": okScript},
			wantID:       "bad-field",
			wantSubstr:   "清单字段无效",
			checkSibling: true,
		},
		{
			name: "scriptSource forbidden in manifest",
			manifest: `{ "modes": [
				{ "id": "bad-src", "title": "禁源码", "script": "ok.star", "scriptSource": "def run(r): pass", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"ok.star": okScript},
			wantID:     "bad-src",
			wantSubstr: "scriptSource",
		},
		{
			name: "invalid mode id",
			manifest: `{ "modes": [
				{ "id": "Bad_ID!", "title": "坏ID", "script": "ok.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"ok.star": okScript},
			wantID:     "Bad_ID!",
			wantSubstr: "不合法",
		},
		{
			name: "duplicate role id",
			manifest: `{ "modes": [
				{ "id": "dup-role", "title": "重角色", "script": "ok.star", "roles": [{"id": "m", "minCount": 1}, {"id": "m", "minCount": 1}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"ok.star": okScript},
			wantID:     "dup-role",
			wantSubstr: "重复",
		},
		{
			name: "minCount greater than maxCount",
			manifest: `{ "modes": [
				{ "id": "bad-bounds", "title": "坏人数", "script": "ok.star", "roles": [{"id": "m", "minCount": 3, "maxCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"ok.star": okScript},
			wantID:     "bad-bounds",
			wantSubstr: "minCount",
		},
		{
			name: "missing defaults maxRounds",
			manifest: `{ "modes": [
				{ "id": "no-rounds", "title": "缺轮数", "script": "ok.star", "roles": [{"id": "m", "minCount": 2}] }
			] }`,
			scripts:    map[string]string{"ok.star": okScript},
			wantID:     "no-rounds",
			wantSubstr: "defaults.maxRounds 必须 ≥ 1",
		},
		{
			name: "missing script file",
			manifest: `{ "modes": [
				{ "id": "no-script", "title": "缺脚本", "script": "missing.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			wantID:     "no-script",
			wantSubstr: "读取脚本",
		},
		{
			name: "starlark syntax error",
			manifest: `{ "modes": [
				{ "id": "bad-syntax", "title": "语法错", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "def run(room:\n    pass\n"},
			wantID:     "bad-syntax",
			wantSubstr: "脚本语法错误",
		},
		{
			name: "starlark resolve undefined name",
			manifest: `{ "modes": [
				{ "id": "undef-var", "title": "未定义", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "def run(room):\n    return missing_name\n"},
			wantID:     "undef-var",
			wantSubstr: "undefined",
		},
		{
			name: "starlark resolve illegal top-level control",
			manifest: `{ "modes": [
				{ "id": "top-if", "title": "顶层控制", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "if True:\n    pass\ndef run(room):\n    pass\n"},
			wantID:     "top-if",
			wantSubstr: "脚本静态检查失败",
		},
		{
			name: "missing def run",
			manifest: `{ "modes": [
				{ "id": "no-run", "title": "缺run", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "def helper(x):\n    return x\n"},
			wantID:     "no-run",
			wantSubstr: "def run",
		},
		{
			name: "def run wrong arity",
			manifest: `{ "modes": [
				{ "id": "bad-run-arity", "title": "run参数错", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "def run(room, extra):\n    pass\n"},
			wantID:     "bad-run-arity",
			wantSubstr: "def run 必须接收 1 个参数",
		},
		{
			name: "def finale wrong arity",
			manifest: `{ "modes": [
				{ "id": "bad-finale-arity", "title": "finale参数错", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "def run(room):\n    pass\ndef finale():\n    pass\n"},
			wantID:     "bad-finale-arity",
			wantSubstr: "def finale 必须接收 1 个参数",
		},
		{
			name: "load disallowed module",
			manifest: `{ "modes": [
				{ "id": "bad-load", "title": "非法load", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "load(\"other.star\", \"x\")\ndef run(room):\n    return x\n"},
			wantID:     "bad-load",
			wantSubstr: HelperModule,
		},
		{
			name: "load unknown helper symbol",
			manifest: `{ "modes": [
				{ "id": "bad-sym", "title": "未知符号", "script": "bad.star", "roles": [{"id": "m", "minCount": 2}], "defaults": {"maxRounds": 3} }
			] }`,
			scripts:    map[string]string{"bad.star": "load(\"@molchuan//discussion.star\", \"no_such_fn\")\ndef run(room):\n    return no_such_fn\n"},
			wantID:     "bad-sym",
			wantSubstr: "未导出符号",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wsDir := t.TempDir()
			writeTestFile(t, filepath.Join(wsDir, ".molchuan", ManifestFilename), tc.manifest)
			for rel, body := range tc.scripts {
				writeTestFile(t, filepath.Join(wsDir, ".molchuan", rel), body)
			}

			infos := LoadModes("", wsDir)
			var target, sibling *nodev1.DiscussionModeInfo
			for _, info := range infos {
				if info.Source != "workspace" {
					continue
				}
				if info.GetMode().GetId() == tc.wantID {
					target = info
				}
				if info.GetMode().GetId() == "ok-sib" {
					sibling = info
				}
			}
			if target == nil {
				t.Fatalf("expected workspace mode entry %q in %+v", tc.wantID, infos)
			}
			if !strings.Contains(target.Error, tc.wantSubstr) {
				t.Fatalf("error = %q, want substring %q", target.Error, tc.wantSubstr)
			}
			if tc.checkSibling && (sibling == nil || sibling.Error != "") {
				t.Fatalf("expected sibling ok-sib to succeed, got %+v", sibling)
			}
		})
	}
}
