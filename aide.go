package system

import (
	"context"
	"os/exec"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/invopop/jsonschema"
)

// For mocking in tests
var execCommand = exec.Command

// CheckAideIntegrity runs an AIDE integrity check.
// NOTE: This tool likely requires root privileges to run correctly.
func CheckAideIntegrity(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	t, _ := translations.TranslationHelper()
	return mcp.Tool{
			Name:        "security_checkAideIntegrity",
			Description: t("TOOL_CHECK_AIDE_INTEGRITY_DESCRIPTION", "Runs an AIDE (Advanced Intrusion Detection Environment) integrity check. Requires AIDE to be installed and initialized. May require root privileges."),
			InputSchema: jsonschema.Reflect(&mcp.EmptyInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			// The 'aide' command might need to be run with sudo.
			// For simplicity, we assume it's in the PATH and has correct permissions.
			// A production setup might require a sudoers configuration.
			cmd := execCommand("aide", "--check")
			output, err := cmd.CombinedOutput()

			// AIDE exits with specific codes based on findings.
			// Exit code 0: No differences found.
			// Exit codes 1-7: Differences found and new files/dirs.
			// We don't treat these as errors, but as successful checks with findings.
			if err != nil {
				if exitErr, ok := err.(*exec.ExitError); ok {
					// We check if the exit code is within the "found differences" range.
					// See 'man aide' for exit status codes.
					if exitErr.ExitCode() > 0 && exitErr.ExitCode() <= 7 {
						// This is an expected outcome, not a tool failure.
						// The output contains the report.
					} else {
						// A different exit code indicates a real error (e.g., config error, command not found).
						return mcp.NewToolResultError("AIDE command failed with an unexpected error: %v. Output: %s", err, string(output)), nil
					}
				} else {
					// Not an ExitError, so something else went wrong (e.g., command not found).
					return mcp.NewToolResultError("failed to execute AIDE command: %v", err), nil
				}
			}

			return mcp.NewToolResult(mcp.TextContent{
				Text:     string(output),
				MIMEType: "text/plain",
			}), nil
		}
}