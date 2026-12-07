//go:build windows

package node

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// loginEnv returns the environment Windows gives a program started now:
// system variables from HKLM overlaid with user variables from HKCU (which is
// where setx writes). Path keeps the system directories ahead of the user's.
func loginEnv(_ map[string]bool) (map[string]string, error) {
	env := make(map[string]string)
	for _, k := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
		{registry.CURRENT_USER, `Environment`},
	} {
		vals, err := readRegistryEnv(k.root, k.path)
		if err != nil {
			return nil, err
		}
		for name, val := range vals {
			if name == "PATH" && env["PATH"] != "" {
				if val != "" {
					env["PATH"] = env["PATH"] + ";" + val
				}
				continue
			}
			env[name] = val
		}
	}
	return env, nil
}

func readRegistryEnv(root registry.Key, path string) (map[string]string, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()

	names, err := key.ReadValueNames(0)
	if err != nil {
		return nil, err
	}
	vals := make(map[string]string, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		val, valType, err := key.GetStringValue(name)
		if errors.Is(err, registry.ErrUnexpectedType) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if valType == registry.EXPAND_SZ {
			if val, err = registry.ExpandString(val); err != nil {
				return nil, err
			}
		}
		vals[envKey(name)] = val
	}
	return vals, nil
}
