package system

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/invopop/jsonschema"
)

// GetAppArmorStatus retrieves the status of the AppArmor service.
// This is a Linux-specific tool.
func GetAppArmorStatus(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	t, _ := translations.TranslationHelper()
	return mcp.Tool{
			Name:        "security_getAppArmorStatus",
			Description: t("TOOL_GET_APPARMOR_STATUS_DESCRIPTION", "Retrieves the status of the AppArmor service. Returns an error if not on Linux or if AppArmor is not installed."),
			InputSchema: jsonschema.Reflect(&mcp.EmptyInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			cmd := exec.Command("systemctl", "status", "apparmor.service")
			output, err := cmd.CombinedOutput()
			if err != nil {
				// This could be because systemctl is not found, or the service doesn't exist.
				// Provide a more helpful error message.
				return mcp.NewToolResultError("failed to execute systemctl command to get AppArmor status: %v. Output: %s", err, string(output)), nil
			}

			status := parseSystemctlStatus(string(output))

			result, err := json.Marshal(status)
			if err != nil {
				return nil, th.Errorf(err, "failed to marshal apparmor status")
			}

			return mcp.NewToolResult(mcp.TextContent{
				Text:     string(result),
				MIMEType: "application/json",
			}), nil
		}
}

type AppArmorStatus struct {
	IsActive bool   `json:"isActive"`
	Status   string `json:"status"`
	Raw      string `json:"raw"`
}

func parseSystemctlStatus(output string) AppArmorStatus {
	isActive := strings.Contains(output, "Active: active (exited)") || strings.Contains(output, "Active: active (running)")
	statusLine := "unknown"
	for _, line := range strings.Split(output, "\n") {
		trimmedLine := strings.TrimSpace(line)
		if strings.HasPrefix(trimmedLine, "Active:") {
			statusLine = trimmedLine
			break
		}
	}

	return AppArmorStatus{IsActive: isActive, Status: statusLine, Raw: output}
}