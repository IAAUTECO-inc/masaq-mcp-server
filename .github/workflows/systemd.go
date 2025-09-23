package system

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/invopop/jsonschema"
)

// For mocking in tests
var execCommand = exec.Command

// SystemdService represents a single systemd service unit.
type SystemdService struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

// ListActiveSystemdServices retrieves a list of active systemd services.
// This is a Linux-specific tool.
func ListActiveSystemdServices(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	return mcp.Tool{
			Name:        "system_listActiveServices",
			Description: "Retrieves a list of active systemd services. Returns an error if not on a systemd-based Linux.",
			InputSchema: jsonschema.Reflect(&mcp.EmptyInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			// Use --no-pager to prevent interactive output, and --no-legend to simplify parsing.
			cmd := execCommand("systemctl", "list-units", "--type=service", "--state=active", "--no-pager", "--no-legend")
			output, err := cmd.CombinedOutput()
			if err != nil {
				return mcp.NewToolResultError("failed to execute systemctl command to list active services: %v. Output: %s", err, string(output)), nil
			}

			services := parseSystemdListUnits(string(output))

			result, err := json.Marshal(services)
			if err != nil {
				return nil, th.Errorf(err, "failed to marshal systemd services list")
			}

			return mcp.NewToolResult(mcp.TextContent{
				Text:     string(result),
				MIMEType: "application/json",
			}), nil
		}
}

func parseSystemdListUnits(output string) []SystemdService {
	var services []SystemdService
	lines := strings.Split(strings.TrimSpace(output), "\n")

	for _, line := range lines {
		trimmedLine := strings.TrimPrefix(strings.TrimSpace(line), "●")
		trimmedLine = strings.TrimSpace(trimmedLine)
		parts := strings.Fields(trimmedLine)
		if len(parts) < 4 {
			continue
		}

		description := strings.Join(parts[4:], " ")
		services = append(services, SystemdService{
			Unit:        parts[0],
			Load:        parts[1],
			Active:      parts[2],
			Sub:         parts[3],
			Description: description,
		})
	}

	return services
}