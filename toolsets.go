package system

import (
	"github.com/github/github-mcp-server/pkg/toolsets"
)

// DefaultTools is the list of default system toolsets enabled on startup.
var DefaultTools = []string{"security"}

// AllToolsets returns a map of all available system toolsets for documentation generation.
func AllToolsets() map[string]*toolsets.Toolset {
	return map[string]*toolsets.Toolset{
		"security": SecurityToolset(),
	}
}

// SecurityToolset returns a toolset with security-related tools.
func SecurityToolset() *toolsets.Toolset {
	return &toolsets.Toolset{
		Name:        "security",
		Description: "Tools for interacting with system security features.",
		Tools: []toolsets.ToolFactory{
			GetAppArmorStatus,
		},
	}
}