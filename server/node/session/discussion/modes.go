package discussion

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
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

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// ManifestFilename is the JSONC manifest listing discussion modes.
	ManifestFilename = "discussion-modes.json"
	// HelperModule is the only Starlark module that mode scripts may load in P1.
	HelperModule = "@trizano//discussion.star"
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
	predeclared := func(name string) bool { return name == "normalize_stance" || name == "parse_mentions" }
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

// HelperScript returns the embedded `@trizano//discussion.star` source.
func HelperScript() string {
	b, err := builtinModesFS.ReadFile("modes/discussion.star")
	if err != nil {
		panic(fmt.Sprintf("read embedded discussion.star: %v", err))
	}
	return string(b)
}

// LoadModes reads discussion modes from built-in assets, `<nodeRoot>/discussion-modes.json`,
// and `<workspaceDir>/.trizano/discussion-modes.json`, overriding by id with
// precedence workspace > user > builtin. Invalid entries are returned with a
// non-empty Error without affecting sibling modes.
func LoadModes(nodeRoot, workspaceDir string) []*nodev1.DiscussionModeInfo {
	var out []*nodev1.DiscussionModeInfo
	indexByID := make(map[string]int)
	builtins := loadBuiltinModes()
	builtinIDs := make(map[string]bool, len(builtins))
	for _, info := range builtins {
		if id := info.GetMode().GetId(); id != "" {
			builtinIDs[id] = true
		}
	}

	merge := func(layer []*nodev1.DiscussionModeInfo) {
		seenInLayer := make(map[string]bool, len(layer))
		for _, info := range layer {
			id := info.GetMode().GetId()
			if info.Source != "builtin" && builtinIDs[id] {
				info.OverridesBuiltin = true
			}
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

	merge(builtins)
	if nodeRoot != "" {
		merge(loadDiskModes(filepath.Join(nodeRoot, ManifestFilename), "user"))
	}
	if workspaceDir != "" {
		merge(loadDiskModes(filepath.Join(workspaceDir, ".trizano", ManifestFilename), "workspace"))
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
	return builtinModesFS.ReadFile(path.Join("modes", rel))
}

func readDiskScript(baseDir, rel string) ([]byte, error) {
	return os.ReadFile(filepath.Join(baseDir, filepath.FromSlash(rel)))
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

	std, err := hujson.Standardize(raw)
	if err != nil {
		return failFile(fmt.Sprintf("JSONC 语法错误：%v", err))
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

	mode := &nodev1.DiscussionMode{}
	if err := unmarshal.Unmarshal(entryRaw, mode); err != nil {
		return fail(fmt.Sprintf("清单字段无效：%v", err))
	}
	if mode.ScriptSource != "" {
		return fail("清单中不允许设置 scriptSource")
	}
	if err := validateModeFields(mode); err != nil {
		return fail(err.Error())
	}
	src, err := readScript(mode.Script)
	if err != nil {
		return fail(fmt.Sprintf("读取脚本 %q 失败：%v", mode.Script, err))
	}
	if err := validateScript(mode.Script, src); err != nil {
		return fail(err.Error())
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
		for _, g := range r.Write {
			if err := validateWriteGlob(g); err != nil {
				return fmt.Errorf("角色 %q 的 write 规则 %q 无效：%v", r.Id, g, err)
			}
		}
	}
	if mode.Defaults == nil || mode.Defaults.MaxRounds < 1 {
		return errors.New("defaults.maxRounds 必须 ≥ 1")
	}
	if mode.Defaults.MaxWallSeconds < 0 || mode.Defaults.MaxCostUsd < 0 {
		return errors.New("defaults 中的预算字段不能为负数")
	}
	return nil
}

func validateWriteGlob(g string) error {
	if strings.TrimSpace(g) == "" {
		return errors.New("不能为空")
	}
	if strings.HasPrefix(g, "/") || filepath.IsAbs(g) {
		return errors.New("必须是相对路径")
	}
	for _, seg := range strings.Split(g, "/") {
		if seg == ".." {
			return errors.New("不能包含 ..")
		}
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("glob 语法无效：%v", err)
		}
	}
	return nil
}

func validateScript(filename string, src []byte) error {
	file, err := StarlarkOptions.Parse(filename, src, 0)
	if err != nil {
		var synErr syntax.Error
		if errors.As(err, &synErr) && strings.HasPrefix(synErr.Msg, "got newline") && synErr.Pos.Line > 1 {
			lines := strings.Split(string(src), "\n")
			prevLine := synErr.Pos.Line - 1
			col := len([]rune(strings.TrimSuffix(lines[prevLine-1], "\r"))) + 1
			return fmt.Errorf("脚本语法错误：%s:%d:%d: %s", synErr.Pos.Filename(), prevLine, col, synErr.Msg)
		}
		return fmt.Errorf("脚本语法错误：%v", err)
	}
	if err := resolve.File(file, isScriptPredeclared, starlark.Universe.Has); err != nil {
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

// CreateMode writes either a workspace override of a built-in/user mode or a
// brand-new workspace mode into `<workspaceDir>/.trizano/`.
func CreateMode(nodeRoot, workspaceDir string, req *nodev1.CreateDiscussionModeRequest) (*nodev1.CreateDiscussionModeResponse, error) {
	infos := LoadModes(nodeRoot, workspaceDir)
	from := strings.ToLower(strings.TrimSpace(req.From))

	var (
		id          string
		entry       *nodev1.DiscussionMode
		scriptBytes []byte
	)

	if req.Override {
		if from == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "覆盖模式时必须指定模板 id（from）")
		}
		var match *nodev1.DiscussionModeInfo
		for _, info := range infos {
			if info.GetMode().GetId() == from {
				match = info
				break
			}
		}
		if match == nil {
			return nil, connect.Errorf(connect.CodeNotFound, "模板模式 %q 不存在", req.From)
		}
		if match.Source == "workspace" {
			return nil, connect.Errorf(connect.CodeAlreadyExists, "当前仓库已存在模式 %q", from)
		}
		mode, err := ResolveMode(infos, from)
		if err != nil {
			return nil, err
		}
		id = mode.Id
		entry = proto.Clone(mode).(*nodev1.DiscussionMode)
		scriptBytes = []byte(mode.ScriptSource)
	} else {
		id = strings.TrimSpace(req.Id)
		if !modeIDRe.MatchString(id) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 id %q 不合法（需匹配 ^[a-z0-9][a-z0-9_-]{0,63}$）", id)
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "模式名称不能为空")
		}
		for _, info := range infos {
			if info.GetMode().GetId() == id {
				return nil, connect.Errorf(connect.CodeAlreadyExists, "模式 id %q 已存在", id)
			}
		}
		if from == "" {
			src, err := builtinModesFS.ReadFile("modes/skeleton.star")
			if err != nil {
				panic(fmt.Sprintf("read embedded skeleton.star: %v", err))
			}
			entry = &nodev1.DiscussionMode{
				Id:          id,
				Title:       title,
				Description: "自定义讨论模式。",
				Roles: []*nodev1.DiscussionRole{
					{
						Id:       "member",
						Label:    "成员",
						Prompt:   "你是讨论成员。请独立思考并基于事实或代码依据发表观点。",
						MinCount: 2,
						MaxCount: 6,
					},
				},
				Defaults: &nodev1.DiscussionBudget{
					MaxRounds:      3,
					MaxWallSeconds: 1800,
				},
			}
			scriptBytes = src
		} else {
			tmpl, err := ResolveMode(infos, from)
			if err != nil {
				return nil, err
			}
			entry = proto.Clone(tmpl).(*nodev1.DiscussionMode)
			entry.Id = id
			entry.Title = title
			scriptBytes = []byte(tmpl.ScriptSource)
		}
	}

	scriptRel := "modes/" + strings.ReplaceAll(id, "-", "_") + ".star"
	wsScriptPath := ".trizano/" + scriptRel
	cfgDir := filepath.Join(workspaceDir, ".trizano")
	scriptDisk := filepath.Join(cfgDir, filepath.FromSlash(scriptRel))
	if _, err := os.Stat(scriptDisk); err == nil {
		return nil, connect.Errorf(connect.CodeAlreadyExists, "脚本文件 %q 已存在", wsScriptPath)
	}

	entry.Script = scriptRel
	entry.ScriptSource = ""
	rawEntry, err := protojson.Marshal(entry)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "序列化模式配置失败：%v", err)
	}

	manifestDisk := filepath.Join(cfgDir, ManifestFilename)
	outManifest, err := appendManifestMode(manifestDisk, rawEntry)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(scriptDisk), 0o755); err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "创建目录失败：%v", err)
	}
	if err := os.WriteFile(scriptDisk, scriptBytes, 0o644); err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "写入脚本文件失败：%v", err)
	}
	if err := os.WriteFile(manifestDisk, outManifest, 0o644); err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "写入清单文件失败：%v", err)
	}

	return &nodev1.CreateDiscussionModeResponse{
		ManifestPath: ".trizano/" + ManifestFilename,
		ScriptPath:   wsScriptPath,
		Id:           id,
	}, nil
}

// DeleteMode removes a workspace mode from `<workspaceDir>/.trizano/discussion-modes.json`
// using a hujson Patch (preserving comments and formatting), removes the manifest
// when no modes remain, deletes the script file when it lives inside `.trizano/`
// and is unreferenced by siblings, and prunes empty `.trizano/modes/` and
// `.trizano/` directories. It returns the workspace-relative paths modified or deleted.
func DeleteMode(workspaceDir, id string) ([]string, error) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "模式 id 不能为空")
	}

	cfgDir := filepath.Join(workspaceDir, ".trizano")
	manifestDisk := filepath.Join(cfgDir, ManifestFilename)
	raw, err := os.ReadFile(manifestDisk)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, connect.Errorf(connect.CodeNotFound, "当前仓库不存在模式 %q", id)
		}
		return nil, connect.Errorf(connect.CodeInternal, "读取清单文件失败：%v", err)
	}

	doc, err := hujson.Parse(raw)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "清单 JSONC 语法错误：%v", err)
	}
	std := doc.Clone()
	std.Standardize()

	var parsed struct {
		Modes []struct {
			ID     string `json:"id"`
			Script string `json:"script"`
		} `json:"modes"`
	}
	if err := json.Unmarshal(std.Pack(), &parsed); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "清单格式无效：%v", err)
	}

	targetIdx := -1
	var targetScript string
	for i, m := range parsed.Modes {
		if m.ID == key {
			targetIdx = i
			targetScript = m.Script
			break
		}
	}
	if targetIdx < 0 {
		return nil, connect.Errorf(connect.CodeNotFound, "当前仓库不存在模式 %q", id)
	}

	paths := []string{".trizano/" + ManifestFilename}
	if len(parsed.Modes) == 1 {
		if err := os.Remove(manifestDisk); err != nil {
			return nil, connect.Errorf(connect.CodeInternal, "删除清单文件失败：%v", err)
		}
	} else {
		patch := fmt.Sprintf(`[{"op":"remove","path":"/modes/%d"}]`, targetIdx)
		if err := doc.Patch([]byte(patch)); err != nil {
			return nil, connect.Errorf(connect.CodeInternal, "更新清单失败：%v", err)
		}
		if err := os.WriteFile(manifestDisk, doc.Pack(), 0o644); err != nil {
			return nil, connect.Errorf(connect.CodeInternal, "写入清单文件失败：%v", err)
		}
	}

	if targetScript != "" {
		targetDisk := filepath.Clean(filepath.Join(cfgDir, filepath.FromSlash(targetScript)))
		rel, rerr := filepath.Rel(cfgDir, targetDisk)
		inside := rerr == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
		if inside {
			referenced := false
			for i, m := range parsed.Modes {
				if i == targetIdx || m.Script == "" {
					continue
				}
				if filepath.Clean(filepath.Join(cfgDir, filepath.FromSlash(m.Script))) == targetDisk {
					referenced = true
					break
				}
			}
			if !referenced {
				if err := os.Remove(targetDisk); err == nil {
					paths = append(paths, ".trizano/"+filepath.ToSlash(rel))
				} else if !errors.Is(err, os.ErrNotExist) {
					return nil, connect.Errorf(connect.CodeInternal, "删除脚本文件失败：%v", err)
				}
			}
		}
	}

	_ = os.Remove(filepath.Join(cfgDir, "modes"))
	_ = os.Remove(cfgDir)
	return paths, nil
}

func appendManifestMode(manifestDisk string, rawEntry []byte) ([]byte, error) {
	raw, err := os.ReadFile(manifestDisk)
	if errors.Is(err, os.ErrNotExist) {
		doc := struct {
			Modes []json.RawMessage `json:"modes"`
		}{Modes: []json.RawMessage{rawEntry}}
		out, merr := json.MarshalIndent(doc, "", "  ")
		if merr != nil {
			return nil, connect.Errorf(connect.CodeInternal, "序列化清单失败：%v", merr)
		}
		return append(out, '\n'), nil
	}
	if err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "读取清单文件失败：%v", err)
	}

	doc, err := hujson.Parse(raw)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "清单 JSONC 语法错误：%v", err)
	}
	prettyEntry, err := json.MarshalIndent(json.RawMessage(rawEntry), "    ", "  ")
	if err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "序列化模式配置失败：%v", err)
	}
	patch := fmt.Sprintf(`[{"op":"add","path":"/modes/-","value":%s}]`, prettyEntry)
	if err := doc.Patch([]byte(patch)); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "追加模式到清单失败：%v", err)
	}
	if arr, ok := doc.Find("/modes").Value.(*hujson.Array); ok && len(arr.Elements) > 0 {
		arr.Elements[len(arr.Elements)-1].BeforeExtra = hujson.Extra("\n    ")
	}
	return doc.Pack(), nil
}
