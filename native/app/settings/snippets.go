package settings

// The user's code snippets: one document in VS Code's snippet format, which the
// IDE opens in its editor under SnippetsPath, as it does settings.json under
// IDEJSONPath, and which saving keeps on this device. What is in it is the
// snippets package's to read.

// SnippetsPath is the path the user's snippets are opened under in the IDE's
// editor.
const SnippetsPath = "trizano-settings://snippets.code-snippets"

// snippetsKey is where the document is kept.
const snippetsKey = "trizano:snippets:v1"

// IsDocument reports whether a path is of a document this device keeps, which
// is one buffer for every workspace and no file of a node.
func IsDocument(path string) bool { return path == IDEJSONPath || path == SnippetsPath }

// UserSnippets is the text of the user's snippets, "" while there is none.
func (s *Settings) UserSnippets() string {
	text, _ := s.st.Local.Get(snippetsKey)
	return text
}

// SetUserSnippets keeps the text of the user's snippets, forgetting an empty one.
func (s *Settings) SetUserSnippets(text string) {
	if text == "" {
		s.st.Local.Remove(snippetsKey)
		return
	}
	s.st.Local.Set(snippetsKey, text)
}
