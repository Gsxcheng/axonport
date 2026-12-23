// Package brand holds the program's name. Nothing else in the code spells it.
package brand

const (
	Name = "AxonPort"  // in the window, the tray and messages
	ID   = "axonport"  // folders, the local file and what clients see
	Env  = "AXONPORT_" // start of every environment variable
)

// Earlier lists the ids of earlier builds. Settings and tokens found under one
// of them are taken over once, the first match only, so that clients that hold
// a token keep working.
var Earlier = []string{"omniport", "mcp-powerstrip"}

// EarlierLogin lists the names under which earlier builds start at login.
var EarlierLogin = []string{"omniport", "mcp-powerstrip", "MCPPowerstrip"}
