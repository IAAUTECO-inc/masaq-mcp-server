package system

import (
	"context"
	"encoding/json"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/invopop/jsonschema"
	"github.com/shirou/gopsutil/v3/process"
)

// ProcessInfo represents information about a single running process.
type ProcessInfo struct {
	PID        int32   `json:"pid"`
	Name       string  `json:"name"`
	Username   string  `json:"username"`
	CPUPercent float64 `json:"cpuPercent"`
	MemPercent float32 `json:"memPercent"`
	Cmdline    string  `json:"cmdline"`
}

// ListProcesses retrieves a list of currently running processes.
// This tool is cross-platform thanks to gopsutil.
func ListProcesses(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	return mcp.Tool{
			Name:        "system_listProcesses",
			Description: "Retrieves a list of currently running processes on the system.",
			InputSchema: jsonschema.Reflect(&mcp.EmptyInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			procs, err := process.Processes()
			if err != nil {
				return mcp.NewToolResultError("failed to list processes: %v", err), nil
			}

			var processInfos []ProcessInfo
			for _, p := range procs {
				// It's possible for a process to disappear while we're iterating.
				// We'll ignore errors for individual processes to get as much data as possible.
				name, _ := p.Name()
				username, _ := p.Username()
				cpu, _ := p.CPUPercent()
				mem, _ := p.MemoryPercent()
				cmd, _ := p.Cmdline()

				processInfos = append(processInfos, ProcessInfo{
					PID:        p.Pid,
					Name:       name,
					Username:   username,
					CPUPercent: cpu,
					MemPercent: mem,
					Cmdline:    cmd,
				})
			}

			result, err := json.Marshal(processInfos)
			if err != nil {
				return nil, th.Errorf(err, "failed to marshal process list")
			}

			return mcp.NewToolResult(mcp.TextContent{
				Text:     string(result),
				MIMEType: "application/json",
			}), nil
		}
}