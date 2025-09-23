package system

import (
	"github.com/github/github-mcp-server/pkg/toolsets"
	"github.com/github/github-mcp-server/pkg/translations"
)

// DefaultTools is the list of default system toolsets enabled on startup.
var DefaultTools = []string{"security", "system", "postgres", "llm", "filesystem"}

// AllToolsets returns a map of all available system toolsets for documentation generation.
func AllToolsets() map[string]*toolsets.Toolset {
	return map[string]*toolsets.Toolset{
		"security": SecurityToolset(),
		"system":   SystemToolset(),
		"postgres": PostgresToolset(),
		"llm":      LLMToolset(),
		"filesystem": FilesystemToolset(),
	}
}

// SecurityToolset returns a toolset with security-related tools.
func SecurityToolset() *toolsets.Toolset {
	t, _ := translations.TranslationHelper()
	return &toolsets.Toolset{
		Name:        "security",
		Description: t("TOOLSET_SECURITY_DESCRIPTION", "Tools for interacting with system security features (e.g., AppArmor)."),
		Tools: []toolsets.ToolFactory{
			GetAppArmorStatus,
			CheckAideIntegrity,
		},
	}
}

// FilesystemToolset returns a toolset for interacting with the local filesystem.
func FilesystemToolset() *toolsets.Toolset {
	t, _ := translations.TranslationHelper()
	return &toolsets.Toolset{
		Name:        "filesystem",
		Description: t("TOOLSET_FILESYSTEM_DESCRIPTION", "Tools for interacting with the local filesystem in a secure way."),
		Tools: []toolsets.ToolFactory{
			ReadLogTail,
		},
	}
}

// SystemToolset returns a toolset with general system introspection tools.
func SystemToolset() *toolsets.Toolset {
	t, _ := translations.TranslationHelper()
	return &toolsets.Toolset{
		Name:        "system",
		Description: t("TOOLSET_SYSTEM_DESCRIPTION", "Tools for general system introspection (e.g., services, processes)."),
		Tools: []toolsets.ToolFactory{
			ListActiveSystemdServices,
			ListProcesses,
		},
	}
}

// PostgresToolset returns a toolset for interacting with PostgreSQL databases.
func PostgresToolset() *toolsets.Toolset {
	t, _ := translations.TranslationHelper()
	return &toolsets.Toolset{
		Name:        "postgres",
		Description: t("TOOLSET_POSTGRES_DESCRIPTION", "Tools for executing read-only queries on a PostgreSQL database."),
		Tools: []toolsets.ToolFactory{
			ExecutePostgresQuery,
		},
	}
}

// LLMToolset returns a toolset for interacting with a local LLM.
func LLMToolset() *toolsets.Toolset {
	t, _ := translations.TranslationHelper()
	return &toolsets.Toolset{
		Name:        "llm",
		Description: t("TOOLSET_LLM_DESCRIPTION", "Tools for interacting with a local Large Language Model."),
		Tools: []toolsets.ToolFactory{
			AnalyzeTextWithLLM,
		},
	}
}