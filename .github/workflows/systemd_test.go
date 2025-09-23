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

// TestHelperProcessSystemd is a helper process for mocking systemctl in systemd tests.
func TestHelperProcessSystemd(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	defer os.Exit(0)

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

	if args[0] == "systemctl" && args[1] == "list-units" {
		mockOutput := os.Getenv("MOCK_SYSTEMCTL_OUTPUT")
		mockExitCode := os.Getenv("MOCK_SYSTEMCTL_EXIT_CODE")

		fmt.Fprint(os.Stdout, mockOutput)

		exitCode, err := strconv.Atoi(mockExitCode)
		if err != nil {
			os.Exit(1)
		}
		os.Exit(exitCode)
	}

	fmt.Fprintf(os.Stderr, "Unknown command for systemd helper: %v\n", args)
	os.Exit(2)
}

func mockExecCommandSystemd(t *testing.T) func(string, ...string) *exec.Cmd {
	return func(command string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcessSystemd", "--", command}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = []string{"GO_WANT_HELPER_PROCESS=1"}
		return cmd
	}
}

func TestParseSystemdListUnits(t *testing.T) {
	input := `  accounts-daemon.service               loaded active running   Accounts Service
● apparmor.service                      loaded active exited    Load AppArmor profiles
  atd.service                           loaded active running   Deferred execution scheduler
`
	services := parseSystemdListUnits(input)
	require.Len(t, services, 3)

	assert.Equal(t, "accounts-daemon.service", services[0].Unit)
	assert.Equal(t, "running", services[0].Sub)
	assert.Equal(t, "Accounts Service", services[0].Description)

	assert.Equal(t, "apparmor.service", services[1].Unit)
	assert.Equal(t, "exited", services[1].Sub)
	assert.Equal(t, "Load AppArmor profiles", services[1].Description)

	assert.Equal(t, "atd.service", services[2].Unit)
	assert.Equal(t, "running", services[2].Sub)
	assert.Equal(t, "Deferred execution scheduler", services[2].Description)
}

func TestListActiveSystemdServices(t *testing.T) {
	tool, _ := ListActiveSystemdServices(nil)
	require.NoError(t, toolsnaps.Test(tool.Name, tool))

	execCommand = mockExecCommandSystemd(t)
	defer func() { execCommand = exec.Command }()

	th := server.NewToolHandler(nil, nil, nil, translations.NullTranslationHelper, 0)

	t.Run("success", func(t *testing.T) {
		mockOutput := `accounts-daemon.service loaded active running Accounts Service
apparmor.service      loaded active exited  Load AppArmor profiles
`
		os.Setenv("MOCK_SYSTEMCTL_OUTPUT", mockOutput)
		os.Setenv("MOCK_SYSTEMCTL_EXIT_CODE", "0")
		defer os.Unsetenv("MOCK_SYSTEMCTL_OUTPUT")
		defer os.Unsetenv("MOCK_SYSTEMCTL_EXIT_CODE")

		_, handler := ListActiveSystemdServices(th)
		request := mcp.ToolRequest{}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.False(t, response.IsError)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)

		var services []SystemdService
		err = json.Unmarshal([]byte(textContent.Text), &services)
		require.NoError(t, err)

		require.Len(t, services, 2)
		assert.Equal(t, "accounts-daemon.service", services[0].Unit)
		assert.Equal(t, "apparmor.service", services[1].Unit)
	})
}