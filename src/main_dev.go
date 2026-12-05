//go:build !windows

package main

// Entry point used only on non-Windows machines so the engine can be
// built and unit-tested during development. The Windows executable uses
// main() from gui_windows.go.
func main() {}
