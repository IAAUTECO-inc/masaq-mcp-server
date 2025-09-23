package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/github/github-mcp-server/internal/toolsnaps"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// execCommand is a variable that holds the function to execute a command.
// It's replaced in tests to mock command execution.
var execCommand = exec.Command

// TestHelperProcess isn't a real test. It's a helper process that gets
// executed by the tests to mock the behavior of external commands.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	defer os.Exit(0)

	// Find the command and arguments passed to the helper.
	args := os.Args
	for len(args) > 0 {
		if args[0] == "--" {
			args = args[1:]
			break
		}
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "No command\n")
		os.Exit(2)
	}

	// Mock the behavior of "systemctl status apparmor.service"
	if args[0] == "systemctl" && args[1] == "status" && args[2] == "apparmor.service" {
		mockOutput := os.Getenv("MOCK_SYSTEMCTL_OUTPUT")
		mockExitCode := os.Getenv("MOCK_SYSTEMCTL_EXIT_CODE")

		fmt.Fprint(os.Stdout, mockOutput)

		exitCode, err := strconv.Atoi(mockExitCode)
		if err != nil {
			os.Exit(1) // Default to error if exit code is not a number
		}
		os.Exit(exitCode)
	}

	fmt.Fprintf(os.Stderr, "Unknown command: %v\n", args)
	os.Exit(2)
}

// mockExecCommand returns a function that executes the test helper process
// instead of the real command.
func mockExecCommand(t *testing.T) func(string, ...string) *exec.Cmd {
	return func(command string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", command}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = []string{"GO_WANT_HELPER_PROCESS=1"}
		return cmd
	}
}

func TestParseSystemctlStatus(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedActive bool
		expectedStatus string
	}{
		{
			name: "active (exited)",
			input: `● apparmor.service - Load AppArmor profiles
     Loaded: loaded (/lib/systemd/system/apparmor.service; enabled; vendor preset: enabled)
     Active: active (exited) since Fri 2024-05-10 10:00:00 UTC; 1 weeks 0 days ago
       Docs: man:apparmor(7)
             https://gitlab.com/apparmor/apparmor/wikis/home/
    Process: 492 ExecStart=/lib/apparmor/apparmor.systemd reload (code=exited, status=0/SUCCESS)
   Main PID: 492 (code=exited, status=0/SUCCESS)
`,
			expectedActive: true,
			expectedStatus: "Active: active (exited) since Fri 2024-05-10 10:00:00 UTC; 1 weeks 0 days ago",
		},
		{
			name: "active (running)",
			input: `● some.service - Some Service
     Loaded: loaded (/etc/systemd/system/some.service; enabled)
     Active: active (running) since Mon 2024-05-20 12:00:00 UTC; 2 days ago
`,
			expectedActive: true,
			expectedStatus: "Active: active (running) since Mon 2024-05-20 12:00:00 UTC; 2 days ago",
		},
		{
			name: "inactive (dead)",
			input: `● apparmor.service - Load AppArmor profiles
     Loaded: loaded (/lib/systemd/system/apparmor.service; disabled)
     Active: inactive (dead)
`,
			expectedActive: false,
			expectedStatus: "Active: inactive (dead)",
		},
		{
			name:           "empty input",
			input:          "",
			expectedActive: false,
			expectedStatus: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := parseSystemctlStatus(tt.input)
			assert.Equal(t, tt.expectedActive, status.IsActive)
			assert.Equal(t, tt.expectedStatus, status.Status)
			assert.Equal(t, tt.input, status.Raw)
		})
	}
}

func TestGetAppArmorStatus(t *testing.T) {
	// Snapshot test for the tool's schema
	tool, _ := GetAppArmorStatus(nil)
	require.NoError(t, toolsnaps.Test(tool.Name, tool))

	// Replace exec.Command with our mock
	execCommand = mockExecCommand(t)
	defer func() { execCommand = exec.Command }()

	// Create a dummy ToolHandler for testing
	th := server.NewToolHandler(nil, nil, nil, translations.NullTranslationHelper, 0)

	t.Run("success - apparmor active", func(t *testing.T) {
		// Setup environment for the helper process
		mockOutput := `● apparmor.service - Load AppArmor profiles
     Loaded: loaded (/lib/systemd/system/apparmor.service; enabled; vendor preset: enabled)
     Active: active (exited) since Fri 2024-05-10 10:00:00 UTC; 1 weeks 0 days ago`
		os.Setenv("MOCK_SYSTEMCTL_OUTPUT", mockOutput)
		os.Setenv("MOCK_SYSTEMCTL_EXIT_CODE", "0")
		defer os.Unsetenv("MOCK_SYSTEMCTL_OUTPUT")
		defer os.Unsetenv("MOCK_SYSTEMCTL_EXIT_CODE")

		_, handler := GetAppArmorStatus(th)
		request := mcp.ToolRequest{} // No arguments needed

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.False(t, response.IsError)
		require.Len(t, response.Content, 1)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)
		assert.Equal(t, "application/json", textContent.MIMEType)

		var status AppArmorStatus
		err = json.Unmarshal([]byte(textContent.Text), &status)
		require.NoError(t, err)

		assert.True(t, status.IsActive)
		assert.Contains(t, status.Status, "Active: active (exited)")
	})

	t.Run("failure - command fails", func(t *testing.T) {
		// Setup environment for the helper process to simulate an error
		mockOutput := "systemctl: command not found"
		os.Setenv("MOCK_SYSTEMCTL_OUTPUT", mockOutput)
		os.Setenv("MOCK_SYSTEMCTL_EXIT_CODE", "127")
		defer os.Unsetenv("MOCK_SYSTEMCTL_OUTPUT")
		defer os.Unsetenv("MOCK_SYSTEMCTL_EXIT_CODE")

		_, handler := GetAppArmorStatus(th)
		request := mcp.ToolRequest{}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.True(t, response.IsError)
		require.Len(t, response.Content, 1)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)

		assert.Contains(t, textContent.Text, "failed to execute systemctl command")
		assert.Contains(t, textContent.Text, "systemctl: command not found")
	})
}
