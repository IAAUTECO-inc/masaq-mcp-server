//go:build !openbsd

package system

// ApplySandbox is a no-op on non-OpenBSD systems.
// Sandboxing for other systems like Linux (AppArmor) or FreeBSD (Jails)
// is handled through external configuration files and startup scripts.
func ApplySandbox() {
	// This function is intentionally empty.
}