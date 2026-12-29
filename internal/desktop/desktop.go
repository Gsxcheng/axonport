// Package desktop holds what differs between systems: opening the page, the tray
// icon, start at login and message boxes. The rest of the program does not
// need it, and a server runs without it.
package desktop

import "runtime"

// Has says whether there is an icon and a window for questions on this system.
const Has = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// TrayOptions is what the tray icon shows and does.
type TrayOptions struct {
	Open          func()
	Status        func(chinese bool) (text string, bad bool) // everything at a glance
	SetLoginStart func(on bool) error
	News          func(chinese bool) string // one line for the menu, or nothing
	Ready         func()                    // the icon is there
	Last          func()                    // stops everything; for a system that ends the program itself
	// Busy says whether this computer runs jobs for another one, and
	// StopJobs ends them all.
	Busy     func() bool
	StopJobs func()
}
