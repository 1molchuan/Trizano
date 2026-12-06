//go:build !darwin && !windows

package acp

import "context"

func readAntigravityIdentity(_ context.Context) string {
	raw, err := readAntigravityTokenFile()
	if err != nil {
		return ""
	}
	return parseAntigravityEmail(raw)
}
