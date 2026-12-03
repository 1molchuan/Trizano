package discussion

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/tailscale/hujson"
	"go.starlark.net/resolve"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

const (
	// ManifestFilename is the JSONC manifest listing discussion modes.
	ManifestFilename = "discussion-modes.json"
	// HelperModule is the only Starlark module that mode scripts may load in P1.
	HelperModule = "@molchuan//discussion.star"
)

// StarlarkOptions configures the Starlark dialect used by discussion mode scripts.
var StarlarkOptions = syntax.FileOptions{
	Set:            true,
	While:          true,
	GlobalReassign: true,
	Recursion:      true,
}

//go:embed modes/*
var builtinModesFS embed.FS

var (
	modeIDRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	helperExports = mustParseHelperExports()
)

func mustParseHelperExports() map[string]bool {
	src, err := builtinModesFS.ReadFile("modes/discussion.star")
	if err != nil {
		panic(fmt.Sprintf("read embedded discussion.star: %v", err))
	}
	file, err := StarlarkOptions.Parse("discussion.star", src, 0)
	if err != nil {
		panic(fmt.Sprintf("parse embedded discussion.star: %v", err))
	}
	predeclared := func(name string) bool { return name == "normalize_stance" }
	if err := resolve.File(file, predeclared, starlark.Universe.Has); err != nil {
		panic(fmt.Sprintf("resolve embedded discussion.star: %v", err))
	}
	exports := make(map[string]bool)
	for _, stmt := range file.Stmts {
		if def, ok := stmt.(*syntax.DefStmt); ok && !strings.HasPrefix(def.Name.Name, "_") {
			exports[def.Name.Name] = true
		}
	}
	return exports
}

// Guide returns the embedded authoring guide printed by `discuss modes --guide`.
func Guide() string {
	b, err := builtinModesFS.ReadFile("modes/GUIDE.md")
	if err != nil {
		panic(fmt.Sprintf("read embedded GUIDE.md: %v", err))
	}
	return string(b)
}

// HelperScript returns the embedded `@molchuan//discussion.star` source.
func HelperScript() string {
	b, err := builtinModesFS.ReadFile("modes/discussion.star")
	if err != nil {
		panic(fmt.Sprintf("read embedded discussion.star: %v", err))
	}
	return string(b)
}

// LoadModes reads discussion modes from built-in assets, `<nodeRoot>/discussion-modes.json`,
// and `<workspaceDir>/.molchuan/discussion-modes.json`, overriding by id with
// precedence workspace > user > builtin. Invalid entries are returned with a
// non-empty Error without affecting sibling modes.
func LoadModes(nodeRoot, workspaceDir string) []*nodev1.DiscussionModeInfo {
	var out []*nodev1.DiscussionModeInfo
	indexByID := make(map[string]int)

	merge := func(layer []*nodev1.DiscussionModeInfo) {
		seenInLayer := make(map[string]bool, len(layer))
		for _, info := range layer {
			id := info.GetMode().GetId()
			if id == "" || seenInLayer[id] {
				out = append(out, info)
				continue
			}
			seenInLayer[id] = true
			if idx, exists := indexByID[id]; exists {
				out[idx] = info
			} else {
				indexByID[id] = len(out)
				out = append(out, info)
			}
		}
	}

	merge(loadBuiltinModes())
	if nodeRoot != "" {
		merge(loadDiskModes(filepath.Join(nodeRoot, ManifestFilename), "user"))
	}
	if workspaceDir != "" {
		merge(loadDiskModes(filepath.Join(workspaceDir, ".molchuan", ManifestFilename), "workspace"))
	}
	return out
}

// BuiltinMode returns a resolved snapshot (including script_source) of a
// built-in mode by id.
func BuiltinMode(id string) (*nodev1.DiscussionMode, bool) {
	mode, err := ResolveMode(loadBuiltinModes(), id)
	if err != nil {
		return nil, false
	}
	return mode, true
}

// ResolveMode looks up id in infos, validates that it has no errors, and
// returns a cloned DiscussionMode snapshot with script_source populated.
func ResolveMode(infos []*nodev1.DiscussionModeInfo, id string) (*nodev1.DiscussionMode, error) {
	key := strings.ToLower(strings.TrimSpace(id))
	var match *nodev1.DiscussionModeInfo
	for _, info := range infos {
		if info.GetMode().GetId() == key {
			match = info
			break
		}
	}
	if match == nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "未知的讨论模式 %q", id)
	}
	if match.Error != "" {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "讨论模式 %q 无效：%s", key, match.Error)
	}
	src, err := readModeScript(match.Source, match.Path, match.Mode.Script)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "读取讨论模式 %q 脚本失败：%v", key, err)
	}
	snap := proto.Clone(match.Mode).(*nodev1.DiscussionMode)
	snap.ScriptSource = string(src)
	return snap, nil
}

// ModeRole looks up a role definition by id on mode.
func ModeRole(mode *nodev1.DiscussionMode, id string) (*nodev1.DiscussionRole, bool) {
	for _, r := range mode.GetRoles() {
		if r.Id == id {
			return r, true
		}
	}
	return nil, false
}

func loadBuiltinModes() []*nodev1.DiscussionModeInfo {
	raw, err := builtinModesFS.ReadFile("modes/" + ManifestFilename)
	if err != nil {
		panic(fmt.Sprintf("read embedded %s: %v", ManifestFilename, err))
	}
	return parseManifest(raw, "builtin", "", func(rel string) ([]byte, error) {
		return readEmbeddedScript(rel)
	})
}

func loadDiskModes(manifestPath, source string) []*nodev1.DiscussionModeInfo {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return []*nodev1.DiscussionModeInfo{{
			Mode:   &nodev1.DiscussionMode{},
			Source: source,
			Path:   filepath.ToSlash(manifestPath),
			Error:  err.Error(),
		}}
	}
	dir := filepath.Dir(manifestPath)
	return parseManifest(raw, source, filepath.ToSlash(manifestPath), func(rel string) ([]byte, error) {
		return readDiskScript(dir, rel)
	})
}

func readModeScript(source, manifestPath, rel string) ([]byte, error) {
	if source == "builtin" {
		return readEmbeddedScript(rel)
	}
	return readDiskScript(filepath.Dir(filepath.FromSlash(manifestPath)), rel)
}

func readEmbeddedScript(rel string) ([]byte, error) {
	clean, err := cleanRelativeScriptPath(rel)
	if err != nil {
		return nil, err
	}
	return builtinModesFS.ReadFile(path.Join("modes", clean))
}

func readDiskScript(baseDir, rel string) ([]byte, error) {
	clean, err := cleanRelativeScriptPath(rel)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return fs.ReadFile(root.FS(), clean)
}

func cleanRelativeScriptPath(rel string) (string, error) {
	s := strings.TrimSpace(rel)
	if s == "" {
		return "", errors.New("script 不能为空")
	}
	if strings.ContainsRune(s, '\\') {
		s = strings.ReplaceAll(s, "\\", "/")
	}
	if strings.HasPrefix(s, "/") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("script 必须是相对路径：%q", rel)
	}
	clean := path.Clean(s)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("script 不能超出清单目录：%q", rel)
	}
	return clean, nil
}

func parseManifest(raw []byte, source, displayPath string, readScript func(rel string) ([]byte, error)) []*nodev1.DiscussionModeInfo {
	failFile := func(msg string) []*nodev1.DiscussionModeInfo {
		return []*nodev1.DiscussionModeInfo{{
			Mode:   &nodev1.DiscussionMode{},
			Source: source,
			Path:   displayPath,
			Error:  msg,
		}}
	}

	if _, err := hujson.Parse(raw); err != nil {
		return failFile(fmt.Sprintf("JSONC 语法错误：%v", err))
	}
	std, err := hujson.Standardize(bytes.Clone(raw))
	if err != nil {
		return failFile(fmt.Sprintf("JSONC 解析失败：%v", err))
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(std, &top); err != nil {
		return failFile(fmt.Sprintf("清单顶层必须是 JSON 对象：%v", err))
	}
	for k := range top {
		if k != "$schema" && k != "modes" {
			return failFile(fmt.Sprintf("未知的顶层字段 %q（仅允许 $schema、modes）", k))
		}
	}
	modesRaw, ok := top["modes"]
	if !ok {
		return failFile("缺少 modes 字段")
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(modesRaw, &entries); err != nil {
		return failFile(fmt.Sprintf("modes 必须是数组：%v", err))
	}

	seenIDs := make(map[string]bool, len(entries))
	infos := make([]*nodev1.DiscussionModeInfo, 0, len(entries))
	unmarshal := protojson.UnmarshalOptions{DiscardUnknown: false}

	for _, entryRaw := range entries {
		info := parseModeEntry(entryRaw, source, displayPath, unmarshal, readScript)
		if id := info.GetMode().GetId(); id != "" {
			if seenIDs[id] && info.Error == "" {
				info.Error = fmt.Sprintf("同文件内存在重复的模式 id %q", id)
			}
			seenIDs[id] = true
		}
		infos = append(infos, info)
	}
	return infos
}

func parseModeEntry(entryRaw []byte, source, displayPath string, unmarshal protojson.UnmarshalOptions, readScript func(rel string) ([]byte, error)) *nodev1.DiscussionModeInfo {
	var peek struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	_ = json.Unmarshal(entryRaw, &peek)

	fail := func(msg string) *nodev1.DiscussionModeInfo {
		return &nodev1.DiscussionModeInfo{
			Mode:   &nodev1.DiscussionMode{Id: peek.ID, Title: peek.Title},
			Source: source,
			Path:   displayPath,
			Error:  msg,
		}
	}

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(entryRaw, &rawMap); err != nil {
		return fail(fmt.Sprintf("模式条目必须是 JSON 对象：%v", err))
	}
	if _, has := rawMap["scriptSource"]; has {
		return fail("清单中不允许设置 scriptSource")
	}
	if _, has := rawMap["script_source"]; has {
		return fail("清单中不允许设置 script_source")
	}

	mode := &nodev1.DiscussionMode{}
	if err := unmarshal.Unmarshal(entryRaw, mode); err != nil {
		return fail(fmt.Sprintf("清单字段无效：%v", err))
	}
	if err := validateModeFields(mode); err != nil {
		return &nodev1.DiscussionModeInfo{
			Mode:   &nodev1.DiscussionMode{Id: mode.Id, Title: mode.Title},
			Source: source,
			Path:   displayPath,
			Error:  err.Error(),
		}
	}
	src, err := readScript(mode.Script)
	if err != nil {
		return &nodev1.DiscussionModeInfo{
			Mode:   &nodev1.DiscussionMode{Id: mode.Id, Title: mode.Title},
			Source: source,
			Path:   displayPath,
			Error:  fmt.Sprintf("读取脚本 %q 失败：%v", mode.Script, err),
		}
	}
	if err := validateScript(mode.Script, src); err != nil {
		return &nodev1.DiscussionModeInfo{
			Mode:   &nodev1.DiscussionMode{Id: mode.Id, Title: mode.Title},
			Source: source,
			Path:   displayPath,
			Error:  err.Error(),
		}
	}
	return &nodev1.DiscussionModeInfo{
		Mode:   mode,
		Source: source,
		Path:   displayPath,
	}
}

func validateModeFields(mode *nodev1.DiscussionMode) error {
	if !modeIDRe.MatchString(mode.Id) {
		return fmt.Errorf("模式 id %q 不合法（需匹配 ^[a-z0-9][a-z0-9_-]{0,63}$）", mode.Id)
	}
	if strings.TrimSpace(mode.Title) == "" {
		return errors.New("title 不能为空")
	}
	if strings.TrimSpace(mode.Script) == "" {
		return errors.New("script 不能为空")
	}
	if len(mode.Roles) == 0 {
		return errors.New("roles 不能为空")
	}
	seenRoles := make(map[string]bool, len(mode.Roles))
	for i, r := range mode.Roles {
		if strings.TrimSpace(r.Id) == "" {
			return fmt.Errorf("roles[%d].id 不能为空", i)
		}
		if seenRoles[r.Id] {
			return fmt.Errorf("角色 id %q 重复", r.Id)
		}
		seenRoles[r.Id] = true
		if r.MinCount < 0 {
			return fmt.Errorf("角色 %q 的 minCount 不能为负数", r.Id)
		}
		if r.MaxCount < 0 {
			return fmt.Errorf("角色 %q 的 maxCount 不能为负数", r.Id)
		}
		if r.MaxCount > 0 && r.MinCount > r.MaxCount {
			return fmt.Errorf("角色 %q 的 minCount(%d) 大于 maxCount(%d)", r.Id, r.MinCount, r.MaxCount)
		}
	}
	if d := mode.Defaults; d != nil {
		if d.MaxRounds < 0 || d.MaxWallSeconds < 0 || d.MaxCostUsd < 0 {
			return errors.New("defaults 中的预算字段不能为负数")
		}
	}
	return nil
}

func validateScript(filename string, src []byte) error {
	file, err := StarlarkOptions.Parse(filename, src, 0)
	if err != nil {
		return fmt.Errorf("脚本语法错误：%v", err)
	}
	if err := resolve.File(file, func(string) bool { return false }, starlark.Universe.Has); err != nil {
		return fmt.Errorf("脚本静态检查失败：%v", err)
	}

	var hasRun, hasFinale bool
	var runDef, finaleDef *syntax.DefStmt

	for _, stmt := range file.Stmts {
		switch s := stmt.(type) {
		case *syntax.LoadStmt:
			mod, ok := s.Module.Value.(string)
			if !ok || mod != HelperModule {
				return fmt.Errorf("%s: load 仅允许加载 %q（收到 %q）", s.Load.String(), HelperModule, s.Module.Raw)
			}
			for _, sym := range s.From {
				if !helperExports[sym.Name] {
					return fmt.Errorf("%s: %s 未导出符号 %q", sym.NamePos.String(), HelperModule, sym.Name)
				}
			}
		case *syntax.DefStmt:
			switch s.Name.Name {
			case "run":
				hasRun = true
				runDef = s
			case "finale":
				hasFinale = true
				finaleDef = s
			}
		}
	}

	if !hasRun {
		return fmt.Errorf("%s: 缺少顶层函数 def run(room)", filename)
	}
	if !isSingleParamDef(runDef) {
		return fmt.Errorf("%s: def run 必须接收 1 个参数", runDef.Def.String())
	}
	if hasFinale && !isSingleParamDef(finaleDef) {
		return fmt.Errorf("%s: def finale 必须接收 1 个参数", finaleDef.Def.String())
	}
	return nil
}

func isSingleParamDef(def *syntax.DefStmt) bool {
	if len(def.Params) != 1 {
		return false
	}
	_, ok := def.Params[0].(*syntax.Ident)
	return ok
}
