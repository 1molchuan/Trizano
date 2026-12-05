// Package service runs trizano-carbon and trizano-h3 in the background for the
// current user, started at boot or logon: a systemd user unit on Linux, a
// launchd agent on macOS, a scheduled task at logon on Windows. Setting one up
// again replaces it.
package service

import "errors"

// Unit is one background program.
type Unit struct {
	// "trizano-carbon" or "trizano-h3": the unit, agent or task name.
	Name string
	// Absolute path of the program to start.
	Exe  string
	Args []string
}

// Status is what the platform says about a unit.
type Status struct {
	Installed bool
	Running   bool
	// The unit file, plist or task path, for messages.
	Path string
	// Linux only: whether the user's units outlive their login sessions
	// (loginctl enable-linger). Always true elsewhere.
	Linger bool
}

var errTODO = errors.New("service: not implemented (plan v0.11 package C)")

// Install writes the unit, enables it and (re)starts it.
func Install(u Unit) error { return errTODO }

// Uninstall stops the unit and removes it. Removing a missing unit is not an error.
func Uninstall(name string) error { return errTODO }

// Query reports the unit's state.
func Query(name string) (Status, error) { return Status{}, errTODO }

// Logs shows the unit's log on stdout: the last lines, then new ones while
// follow is set, until the caller is interrupted.
func Logs(name string, lines int, follow bool) error { return errTODO }
