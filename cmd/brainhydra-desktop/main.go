// Command brainhydra-desktop opens BrainHydra's dashboard without leaving a console open.
// The Windows build uses the GUI subsystem; the child brainhydra.exe keeps serving.
package main

import (
	"os"
	"path/filepath"
	"runtime"

	"brainhydra/internal/proc"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	name := "brainhydra"
	if runtime.GOOS == "windows" {
		name = "brainhydra.exe"
	}
	// The shortcut starts BrainHydra in the notification area, so a coding session
	// does not need the dashboard window open.
	args := append([]string{"desktop", "--tray"}, os.Args[1:]...)
	if err := proc.Start(filepath.Join(filepath.Dir(exe), name), args...); err != nil {
		os.Exit(1)
	}
}
