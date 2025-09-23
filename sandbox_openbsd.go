//go:build openbsd

package system

import (
	"log/slog"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// ApplySandbox restricts the process using OpenBSD's pledge and unveil.
// This function is called at startup on OpenBSD systems.
func ApplySandbox() {
	slog.Info("OpenBSD detected. Applying pledge and unveil sandbox...")

	exePath, err := os.Executable()
	if err != nil {
		slog.Error("Failed to get executable path for unveil, cannot apply sandbox", "error", err)
		panic(err)
	}
	exeDir := filepath.Dir(exePath)

	// Unveil necessary paths. This is a restrictive set.
	// "r" - read, "w" - write, "x" - execute, "c" - create
	pathsToUnveil := map[string]string{
		exeDir:             "r",   // Read access to the binary's directory (for configs, locales, etc.)
		"/etc/resolv.conf": "r",   // For DNS resolution.
		"/bin":             "x",   // For executing system commands like ps, cat.
		"/usr/bin":         "x",   // For other system commands.
		"/usr/sbin":        "x",   // For commands like aide.
		"/var/log":         "r",   // For reading system logs (e.g., filesystem tool).
		"/tmp":             "rwc", // For temporary files or unix sockets (e.g., postgres).
		"/var/run/docker.sock": "rwc", // For Docker toolset communication.
		exeDir + "/audit.log": "rwc", // For the audit log file.
	}

	for path, perms := range pathsToUnveil {
		if err := unix.Unveil(path, perms); err != nil {
			slog.Error("Failed to unveil path, cannot apply sandbox", "path", path, "error", err)
			panic(err)
		}
	}

	// Lock unveil. No more paths can be unveiled after this point.
	if err := unix.UnveilBlock(); err != nil {
		slog.Error("Failed to block unveil, cannot apply sandbox", "error", err)
		panic(err)
	}

	// Pledge promises to restrict system calls.
	promises := "stdio rpath wpath cpath inet dns proc exec"
	if err := unix.Pledge(promises, nil); err != nil {
		slog.Error("Failed to pledge promises, cannot apply sandbox", "error", err)
		panic(err)
	}

	slog.Info("OpenBSD sandbox applied successfully.")
}