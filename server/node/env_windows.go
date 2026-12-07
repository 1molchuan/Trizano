//go:build windows

package node

import "golang.org/x/sys/windows"

// loginEnv returns the environment Windows gives a program the user starts
// now: CreateEnvironmentBlock reads the system and user variables from the
// registry (where installers and setx write them) and adds the per-session
// ones, with Path the system's directories followed by the user's.
func loginEnv(_ map[string]bool) (map[string]string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token); err != nil {
		return nil, err
	}
	defer token.Close()
	env, err := token.Environ(false)
	if err != nil {
		return nil, err
	}
	return parseEnviron(env), nil
}
