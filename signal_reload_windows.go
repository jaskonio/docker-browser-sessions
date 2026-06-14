//go:build windows

package main

// setupConfigReload is a no-op on Windows — SIGHUP is a Unix-only signal.
// Use the -config flag and restart the process to reload browsers.json on Windows.
func setupConfigReload(mgr *configManager, configPath *string) {}
