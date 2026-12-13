// Ported from github.com/Licoy/huncrow internal/lsp/initialize.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// workspaceFolderPlaceholder is replaced with the server's root in
// initialization options, so they can name paths inside the project.
const workspaceFolderPlaceholder = "${workspaceFolder}"

type initializeResult struct {
	Capabilities struct {
		PositionEncoding    PosEncoding     `json:"positionEncoding"`
		TextDocumentSync    json.RawMessage `json:"textDocumentSync"`
		CompletionProvider  json.RawMessage `json:"completionProvider"`
		HoverProvider       json.RawMessage `json:"hoverProvider"`
		DefinitionProvider  json.RawMessage `json:"definitionProvider"`
		DiagnosticProvider  json.RawMessage `json:"diagnosticProvider"`
		SymbolProvider      json.RawMessage `json:"documentSymbolProvider"`
		CodeActionProvider  json.RawMessage `json:"codeActionProvider"`
		RenameProvider      json.RawMessage `json:"renameProvider"`
		ReferencesProvider  json.RawMessage `json:"referencesProvider"`
		ImplProvider        json.RawMessage `json:"implementationProvider"`
		TypeDefProvider     json.RawMessage `json:"typeDefinitionProvider"`
		SignatureProvider   json.RawMessage `json:"signatureHelpProvider"`
		FormatProvider      json.RawMessage `json:"documentFormattingProvider"`
		RangeFormatProvider json.RawMessage `json:"documentRangeFormattingProvider"`
		InlayHintProvider   json.RawMessage `json:"inlayHintProvider"`
		WorkspaceSymbols    json.RawMessage `json:"workspaceSymbolProvider"`
	} `json:"capabilities"`
	ServerInfo serverInfo `json:"serverInfo"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// displayVersion shortens a reported version for display. gopls, for one,
// reports its whole build info as JSON; its "Version" field is the version.
func (info serverInfo) displayVersion() string {
	version := strings.TrimSpace(info.Version)
	if strings.HasPrefix(version, "{") {
		var build struct{ Version string }
		if json.Unmarshal([]byte(version), &build) == nil {
			return build.Version
		}
	}
	return version
}

// capabilities is what a server said it does, as far as the node uses it.
type capabilities struct {
	enc        PosEncoding
	sync       textSync
	completion bool
	resolve    bool
	triggers   []string
	hover      bool
	definition bool
	pull       bool
	pullID     string
	pullAcross bool // interFileDependencies: a save may change other files' diagnostics.
	symbols    bool
	actions    bool
	// actionKinds are the kinds of code action it said it offers, and
	// resolveAction whether it fills actions in on codeAction/resolve.
	actionKinds   []string
	resolveAction bool
	// rename, and prepareRename whether it says ahead what a rename takes.
	rename, prepareRename bool
	references            bool
	implementation        bool
	typeDefinition        bool
	signatures            bool
	// sigTriggers and sigRetriggers are the characters after which it
	// helps with signatures as one types, and again while they show.
	sigTriggers, sigRetriggers   []string
	formatting, rangeFormatting  bool
	inlayHints, workspaceSymbols bool
}

// decodeCapabilities reads the server's initialize result, which is
// untrusted input.
func decodeCapabilities(result initializeResult) (capabilities, error) {
	c := result.Capabilities
	caps := capabilities{enc: c.PositionEncoding}
	switch caps.enc {
	case "":
		caps.enc = PositionUTF16
	case PositionUTF8, PositionUTF16, PositionUTF32:
	default:
		return caps, fmt.Errorf("unsupported position encoding %q", caps.enc)
	}
	var err error
	if caps.sync, err = decodeTextSync(c.TextDocumentSync); err != nil {
		return caps, err
	}
	if caps.completion = providerEnabled(c.CompletionProvider); caps.completion {
		var opts struct {
			TriggerCharacters []string `json:"triggerCharacters"`
			ResolveProvider   bool     `json:"resolveProvider"`
		}
		if bytes.HasPrefix(bytes.TrimSpace(c.CompletionProvider), []byte("{")) {
			if err := json.Unmarshal(c.CompletionProvider, &opts); err != nil {
				return caps, fmt.Errorf("decode completionProvider: %w", err)
			}
		}
		caps.triggers, caps.resolve = opts.TriggerCharacters, opts.ResolveProvider
	}
	caps.hover = providerEnabled(c.HoverProvider)
	caps.definition = providerEnabled(c.DefinitionProvider)
	caps.symbols = providerEnabled(c.SymbolProvider)
	if caps.actions = providerEnabled(c.CodeActionProvider); caps.actions && bytes.HasPrefix(bytes.TrimSpace(c.CodeActionProvider), []byte("{")) {
		var opts struct {
			Kinds   []string `json:"codeActionKinds"`
			Resolve bool     `json:"resolveProvider"`
		}
		if err := json.Unmarshal(c.CodeActionProvider, &opts); err != nil {
			return caps, fmt.Errorf("decode codeActionProvider: %w", err)
		}
		caps.actionKinds, caps.resolveAction = opts.Kinds, opts.Resolve
	}
	if caps.rename = providerEnabled(c.RenameProvider); caps.rename && bytes.HasPrefix(bytes.TrimSpace(c.RenameProvider), []byte("{")) {
		var opts struct {
			Prepare bool `json:"prepareProvider"`
		}
		if err := json.Unmarshal(c.RenameProvider, &opts); err != nil {
			return caps, fmt.Errorf("decode renameProvider: %w", err)
		}
		caps.prepareRename = opts.Prepare
	}
	caps.references = providerEnabled(c.ReferencesProvider)
	caps.implementation = providerEnabled(c.ImplProvider)
	caps.typeDefinition = providerEnabled(c.TypeDefProvider)
	if caps.signatures = providerEnabled(c.SignatureProvider); caps.signatures && bytes.HasPrefix(bytes.TrimSpace(c.SignatureProvider), []byte("{")) {
		var opts struct {
			Triggers   []string `json:"triggerCharacters"`
			Retriggers []string `json:"retriggerCharacters"`
		}
		if err := json.Unmarshal(c.SignatureProvider, &opts); err != nil {
			return caps, fmt.Errorf("decode signatureHelpProvider: %w", err)
		}
		caps.sigTriggers, caps.sigRetriggers = opts.Triggers, opts.Retriggers
	}
	caps.formatting = providerEnabled(c.FormatProvider)
	caps.rangeFormatting = providerEnabled(c.RangeFormatProvider)
	caps.inlayHints = providerEnabled(c.InlayHintProvider)
	caps.workspaceSymbols = providerEnabled(c.WorkspaceSymbols)
	caps.pull, caps.pullID, caps.pullAcross, err = decodeDiagnosticProvider(c.DiagnosticProvider)
	return caps, err
}

// initializeParams is the initialize request for a server running in root.
func initializeParams(root string, options json.RawMessage) (map[string]any, error) {
	expanded, err := expandWorkspaceFolder(options, root)
	if err != nil {
		return nil, err
	}
	params := map[string]any{
		"processId":        os.Getpid(),
		"clientInfo":       map[string]string{"name": "Trizano"},
		"rootUri":          fileURI(root),
		"workspaceFolders": []map[string]string{{"uri": fileURI(root), "name": filepath.Base(root)}},
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []PosEncoding{PositionUTF8, PositionUTF16}},
			"workspace": map[string]any{
				"configuration":         true,
				"workspaceFolders":      true,
				"diagnostics":           map[string]any{"refreshSupport": true},
				"didChangeWatchedFiles": map[string]any{"dynamicRegistration": true},
				// Edits of text only: no resourceOperations, as files are not
				// created, renamed or deleted for a server.
				"applyEdit":      true,
				"workspaceEdit":  map[string]any{"documentChanges": true},
				"executeCommand": map[string]any{},
				"symbol":         map[string]any{"symbolKind": map[string]any{"valueSet": symbolKinds}},
			},
			"window": map[string]any{"workDoneProgress": true},
			"textDocument": map[string]any{
				"synchronization": map[string]any{"didSave": true},
				"publishDiagnostics": map[string]any{
					"versionSupport": true,
					"tagSupport":     map[string]any{"valueSet": []int{1, 2}},
				},
				"diagnostic": map[string]any{"dynamicRegistration": false, "relatedDocumentSupport": true},
				"completion": map[string]any{
					"contextSupport": true,
					"completionItem": map[string]any{
						"snippetSupport": true, "insertReplaceSupport": true,
						"documentationFormat": []string{"markdown", "plaintext"},
						"resolveSupport":      map[string]any{"properties": []string{"documentation", "detail", "additionalTextEdits"}},
					},
				},
				"hover":      map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"definition": map[string]any{"linkSupport": true},
				"documentSymbol": map[string]any{
					"hierarchicalDocumentSymbolSupport": true,
					"symbolKind":                        map[string]any{"valueSet": symbolKinds},
				},
				"codeAction": map[string]any{
					"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{
						"", "quickfix", "refactor", "refactor.extract", "refactor.inline", "refactor.rewrite", "source", "source.organizeImports", "source.fixAll",
					}}},
					"isPreferredSupport": true,
					"disabledSupport":    true,
					"dataSupport":        true,
					"resolveSupport":     map[string]any{"properties": []string{"edit"}},
				},
				// A server that cannot say what a rename takes may answer
				// defaultBehavior: the identifier at the position.
				"rename":         map[string]any{"prepareSupport": true, "prepareSupportDefaultBehavior": 1},
				"references":     map[string]any{},
				"implementation": map[string]any{"linkSupport": true},
				"typeDefinition": map[string]any{"linkSupport": true},
				"signatureHelp": map[string]any{
					"contextSupport": true,
					"signatureInformation": map[string]any{
						"documentationFormat":    []string{"markdown", "plaintext"},
						"parameterInformation":   map[string]any{"labelOffsetSupport": true},
						"activeParameterSupport": true,
					},
				},
				"formatting":      map[string]any{},
				"rangeFormatting": map[string]any{},
				// Hints come whole: no resolving their tooltips or the places
				// their parts name.
				"inlayHint": map[string]any{},
			},
		},
	}
	if len(expanded) != 0 {
		params["initializationOptions"] = expanded
	}
	return params, nil
}

// expandWorkspaceFolder replaces ${workspaceFolder} in every string of a JSON
// initialization option value with root. It returns raw unchanged when the
// placeholder does not occur.
func expandWorkspaceFolder(raw json.RawMessage, root string) (json.RawMessage, error) {
	if len(raw) == 0 || !bytes.Contains(raw, []byte(workspaceFolderPlaceholder)) {
		return raw, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("decode initialization options: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, errors.New("initialization options must be a single JSON value")
	}
	return json.Marshal(expandWorkspaceFolderValue(value, root))
}

func expandWorkspaceFolderValue(value any, root string) any {
	switch value := value.(type) {
	case string:
		return strings.ReplaceAll(value, workspaceFolderPlaceholder, root)
	case []any:
		for i, item := range value {
			value[i] = expandWorkspaceFolderValue(item, root)
		}
	case map[string]any:
		for key, item := range value {
			value[key] = expandWorkspaceFolderValue(item, root)
		}
	}
	return value
}

func providerEnabled(raw json.RawMessage) bool {
	provider := bytes.TrimSpace(raw)
	return len(provider) > 0 && (provider[0] == '{' || bytes.Equal(provider, []byte("true")))
}

func decodeDiagnosticProvider(raw json.RawMessage) (enabled bool, identifier string, interFile bool, err error) {
	raw = bytes.TrimSpace(raw)
	switch {
	case len(raw) == 0 || bytes.Equal(raw, []byte("null")) || bytes.Equal(raw, []byte("false")):
		return false, "", false, nil
	case bytes.Equal(raw, []byte("true")):
		return true, "", false, nil
	case raw[0] == '{':
		var opts struct {
			Identifier            string `json:"identifier"`
			InterFileDependencies bool   `json:"interFileDependencies"`
		}
		if err := json.Unmarshal(raw, &opts); err != nil {
			return false, "", false, fmt.Errorf("decode diagnosticProvider: %w", err)
		}
		return true, opts.Identifier, opts.InterFileDependencies, nil
	}
	return false, "", false, fmt.Errorf("decode diagnosticProvider: unexpected value %s", raw)
}

type textSync struct {
	OpenClose bool            `json:"openClose"`
	Change    int             `json:"change"`
	Save      json.RawMessage `json:"save"`
	didSave   bool
	saveText  bool
}

func decodeTextSync(raw json.RawMessage) (textSync, error) {
	var options textSync
	switch raw = bytes.TrimSpace(raw); {
	case len(raw) == 0 || bytes.Equal(raw, []byte("null")):
		return options, nil
	case raw[0] == '{':
		if err := json.Unmarshal(raw, &options); err != nil {
			return options, fmt.Errorf("decode textDocumentSync: %w", err)
		}
	default:
		if err := json.Unmarshal(raw, &options.Change); err != nil {
			return options, fmt.Errorf("decode textDocumentSync: %w", err)
		}
		options.OpenClose = options.Change != 0
	}
	switch save := strings.TrimSpace(string(options.Save)); save {
	case "", "null", "false":
	case "true":
		options.didSave = true
	default:
		var value struct {
			IncludeText bool `json:"includeText"`
		}
		if err := json.Unmarshal(options.Save, &value); err != nil {
			return options, fmt.Errorf("decode textDocumentSync.save: %w", err)
		}
		options.didSave, options.saveText = true, value.IncludeText
	}
	return options, nil
}
