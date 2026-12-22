// Package tray keeps BrainHydra running from the notification area, so a coding
// session does not need a dashboard window open.
package tray

// Config describes the BrainHydra tray icon. Run shows it and blocks until the user
// picks Quit from its menu.
type Config struct {
	Tip  string
	Open func()
}
