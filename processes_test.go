package system

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/github/github-mcp-server/internal/toolsnaps"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListProcesses(t *testing.T) {
	// This is more of an integration test as it's hard to mock gopsutil.
	// It checks if the tool runs and returns a plausible list of processes.
	tool, _ := ListProcesses(nil)
	require.NoError(t, toolsnaps.Test(tool.Name, tool))

	th := server.NewToolHandler(nil, nil, nil, translations.NullTranslationHelper, 0)
	_, handler := ListProcesses(th)
	request := mcp.ToolRequest{}

	response, err := handler(context.Background(), request)
	require.NoError(t, err)
	require.False(t, response.IsError)

	textContent, ok := response.Content[0].(mcp.TextContent)
	require.True(t, ok)

	var procs []ProcessInfo
	err = json.Unmarshal([]byte(textContent.Text), &procs)
	require.NoError(t, err)

	// Check that we got at least one process
	require.Greater(t, len(procs), 0, "expected to find at least one process")

	// Check if the current test process is in the list
	currentPid := os.Getpid()
	found := assert.Condition(t, func() bool {
		for _, p := range procs {
			if p.PID == int32(currentPid) {
				return true
			}
		}
		return false
	}, "expected to find the current test process (PID %d) in the list", currentPid)
	assert.True(t, found)
}
