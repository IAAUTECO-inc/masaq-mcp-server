package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"masaq-mcp-server/pkg/translations"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type SystemdService struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

func ListSystemdServices(t translations.TranslationHelperFunc) (mcp.Tool, server.ToolHandlerFunc) {
	return mcp.NewTool("services_listSystemdServices",
			mcp.WithDescription(t("TOOL_LIST_SYSTEMD_SERVICES_DESCRIPTION", "Lists all systemd services on the system.")),
			mcp.WithToolAnnotation(mcp.ToolAnnotation{
				Title:        t("TOOL_LIST_SYSTEMD_SERVICES_USER_TITLE", "List Systemd Services"),
				ReadOnlyHint: ToBoolPtr(true),
			}),
		),
		func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			cmd := exec.CommandContext(ctx, "systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend")
			output, err := cmd.Output()
			if err != nil {
				if _, ok := err.(*exec.ExitError); ok {
					return mcp.NewToolResultError(fmt.Sprintf("failed to run systemctl: %v. Is systemd available on this system?", err)), nil
				}
				return mcp.NewToolResultError(fmt.Sprintf("failed to execute systemctl: %v", err)), nil
			}

			lines := strings.Split(string(output), "\n")
			var services []SystemdService
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				if strings.HasPrefix(line, "●") {
					line = strings.TrimSpace(line[len("●"):])
				}
				parts := strings.Fields(line)
				if len(parts) >= 4 {
					services = append(services, SystemdService{Unit: parts[0], Load: parts[1], Active: parts[2], Sub: parts[3], Description: strings.Join(parts[4:], " ")})
				}
			}

			r, err := json.Marshal(services)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal services: %w", err)
			}
			return mcp.NewToolResultText(string(r)), nil
		}
}

func ToBoolPtr(b bool) *bool {
	return &b
}