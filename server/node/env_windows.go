//go:build windows

package node

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// loginPath returns the PATH Windows gives a program started now: the
// system's directories, then the user's, as the registry holds them. CLI
// installers add their directories there, and a running process never sees
// the change.
func loginPath() (string, error) {
	var lists []string
	for _, k := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
		{registry.CURRENT_USER, `Environment`},
	} {
		list, err := registryPath(k.root, k.path)
		if err != nil {
			return "", err
		}
		lists = append(lists, list)
	}
	return strings.Join(lists, ";"), nil
}

// registryPath reads the Path value of an environment key, expanding the
// variables in it; a key without one has no directories.
func registryPath(root registry.Key, path string) (string, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer key.Close()
	list, _, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return registry.ExpandString(list)
}
