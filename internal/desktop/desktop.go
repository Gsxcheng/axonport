// Package desktop holds what differs between systems: opening the page, the tray
// icon, start at login and message boxes. The rest of the program does not
// need it, and a server runs without it.
package desktop

// TrayOptions is what the tray icon shows and does.
type TrayOptions struct {
	Open          func()
	Status        func(chinese bool) (text string, bad bool) // everything at a glance
	SetLoginStart func(on bool) error
	News          func(chinese bool) string // one line for the menu, or nothing
	Ready         func()                    // the icon is there
}
