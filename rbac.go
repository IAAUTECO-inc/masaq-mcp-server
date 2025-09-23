package rbac

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Config holds the RBAC role definitions.
type Config struct {
	Roles map[string]Role `json:"roles"`
}

// Role defines the permissions for a role.
type Role struct {
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// Manager handles RBAC logic.
type Manager struct {
	config Config
}

// NewManager loads the RBAC configuration from a file.
func NewManager(filePath string) (*Manager, error) {
	if filePath == "" {
		filePath = "rbac.json"
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("could not read rbac config file '%s': %w", filePath, err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("could not parse rbac config: %w", err)
	}

	return &Manager{config: config}, nil
}

// Can checks if a role is allowed to perform an action (use a tool).
func (m *Manager) Can(role, toolName string) bool {
	roleConfig, ok := m.config.Roles[role]
	if !ok {
		return false // Role does not exist, deny by default.
	}

	// Check for wildcard permission (e.g., "*") or toolset-level wildcard (e.g., "docker_*")
	toolsetPrefix := strings.Split(toolName, "_")[0] + "_*"
	for _, p := range roleConfig.Permissions {
		if p == "*" || p == toolName || p == toolsetPrefix {
			return true
		}
	}

	return false
}