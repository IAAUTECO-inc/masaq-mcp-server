package system

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/invopop/jsonschema"
)

// ReadLogTailInput defines the input for the filesystem_readLogTail tool.
type ReadLogTailInput struct {
	Path  string `json:"path" jsonschema:"description=The path to the log file to read.,required"`
	Lines int    `json:"lines" jsonschema:"description=The number of lines to read from the end of the file.,default=50"`
}

// isPathInWhitelistedDir checks if the given path is within a whitelisted directory.
// This is a crucial security function to prevent arbitrary file access.
func isPathInWhitelistedDir(path string) (bool, error) {
	whitelistStr := os.Getenv("MASAQ_LOG_DIRECTORY_WHITELIST")
	if whitelistStr == "" {
		// Default to a safe, common log directory if not set.
		whitelistStr = "/var/log"
	}
	whitelistedDirs := strings.Split(whitelistStr, ":")

	// Clean and resolve the input path to prevent directory traversal attacks (e.g., ../../etc/passwd)
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return false, fmt.Errorf("could not resolve absolute path: %w", err)
	}

	for _, dir := range whitelistedDirs {
		cleanDir, err := filepath.Abs(dir)
		if err != nil {
			// A bad whitelist entry shouldn't break everything.
			continue
		}
		if strings.HasPrefix(cleanPath, cleanDir) {
			return true, nil
		}
	}

	return false, nil
}

// ReadLogTail allows reading the last N lines of a specified log file.
// The file must be in a whitelisted directory.
func ReadLogTail(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	return mcp.Tool{
			Name:        "filesystem_readLogTail",
			Description: "Reads the last N lines of a log file from a whitelisted directory.",
			InputSchema: jsonschema.Reflect(&ReadLogTailInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			var args ReadLogTailInput
			if err := json.Unmarshal(request.Arguments, &args); err != nil {
				return mcp.NewToolResultError("invalid arguments: %v", err), nil
			}

			if args.Lines <= 0 {
				args.Lines = 50 // Default value
			}

			// Security check: ensure the path is allowed.
			allowed, err := isPathInWhitelistedDir(args.Path)
			if err != nil {
				return mcp.NewToolResultError("path validation error: %v", err), nil
			}
			if !allowed {
				return mcp.NewToolResultError("access denied: path '%s' is not in a whitelisted directory", args.Path), nil
			}

			file, err := os.Open(args.Path)
			if err != nil {
				return mcp.NewToolResultError("could not open file '%s': %v", args.Path, err), nil
			}
			defer file.Close()

			var lines []string
			scanner := bufio.NewScanner(file)
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
			}

			start := len(lines) - args.Lines
			if start < 0 {
				start = 0
			}

			result := strings.Join(lines[start:], "\n")

			return mcp.NewToolResult(mcp.TextContent{Text: result, MIMEType: "text/plain"}), nil
		}
}