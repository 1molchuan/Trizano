package claude

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

var contextKinds = map[string]nodev1.ContextCategoryKind{
	"used":     nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED,
	"deferred": nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_DEFERRED,
	"buffer":   nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_BUFFER,
	"free":     nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_FREE,
}

// askContext asks how full the context is. The summary answers from the
// last response, without calling the API.
func (c *conn) askContext() {
	c.control(map[string]any{"subtype": "get_context_usage", "detail": "summary"}, func(r *controlResponse) {
		var u contextUsage
		if r.Subtype == "success" && json.Unmarshal(r.Response, &u) == nil {
			c.emit(u.context())
		}
	})
}

// context breaks the window down in the CLI's categories, counting what the
// MCP tools, memory files and skills rows hold.
func (u *contextUsage) context() driver.Context {
	out := driver.Context{UsedTokens: u.TotalTokens, WindowTokens: cmp.Or(u.RawMaxTokens, u.MaxTokens)}
	if u.IsAutoCompactEnabled {
		out.CompactThreshold = u.AutoCompactThreshold
	}
	for _, cat := range u.Categories {
		id := cmp.Or(cat.ID, categoryID(cat.Name))
		category := &nodev1.ContextCategory{Id: id, Name: cat.Name, Tokens: cat.Tokens, Kind: categoryKind(cat.Kind, id, cat.IsDeferred)}
		switch id {
		case "mcp_tools":
			for _, tool := range u.MCPTools {
				if tool.IsLoaded == nil || *tool.IsLoaded {
					category.Count++
				}
			}
		case "memory_files":
			category.Count = int32(len(u.MemoryFiles))
			for _, f := range u.MemoryFiles {
				category.Files = append(category.Files, &nodev1.ContextFile{Path: filepath.ToSlash(f.Path), Tokens: f.Tokens})
			}
		case "skills":
			category.Count = u.Skills.IncludedSkills
		}
		out.Categories = append(out.Categories, category)
	}
	return out
}

// Claude Code 2.1.224 gives a category its name alone; later versions add an
// id, which is the name in snake case, and a kind.
var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

func categoryID(name string) string {
	return strings.Trim(nonWord.ReplaceAllString(strings.ToLower(name), "_"), "_")
}

// categoryKind is the kind the CLI gives, or the one the id tells when it
// gives none.
func categoryKind(kind, id string, deferred bool) nodev1.ContextCategoryKind {
	switch {
	case kind != "":
		return contextKinds[kind]
	case deferred:
		return nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_DEFERRED
	case id == "free_space":
		return nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_FREE
	case strings.HasSuffix(id, "_buffer"):
		return nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_BUFFER
	}
	return nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED
}
