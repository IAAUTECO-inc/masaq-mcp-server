//go:build !no_docker
// +build !no_docker

package system

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/github/github-mcp-server/pkg/toolsets"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/invopop/jsonschema"
	"github.com/mark3labs/mcp-go/mcp"
)

// ContainerActionInput defines the input for actions on a specific container.
type ContainerActionInput struct {
	ContainerID string `json:"containerID" jsonschema:"description=The ID or name of the container.,required"`
}

func DockerToolset(t translations.TranslationHelperFunc) toolsets.Toolset {
	return toolsets.Toolset{
		Name: "docker",
		Tools: []*mcp.Tool{
			{
				Name:        "docker_listContainers",
				Description: t("TOOL_DOCKER_LIST_CONTAINERS_DESCRIPTION", "Lists running Docker containers on the host."),
				InputSchema: jsonschema.Reflect(&toolsets.NoArgs{}),
				Run: func(ctx context.Context, input any) (string, error) {
					cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
					if err != nil {
						return "", fmt.Errorf("failed to create docker client: %w", err)
					}
					defer cli.Close()

					containers, err := cli.ContainerList(ctx, container.ListOptions{})
					if err != nil {
						return "", fmt.Errorf("failed to list containers: %w", err)
					}

					// We create a simpler struct for the output to avoid exposing too much information.
					type SimpleContainer struct {
						ID     string   `json:"id"`
						Names  []string `json:"names"`
						Image  string   `json:"image"`
						State  string   `json:"state"`
						Status string   `json:"status"`
					}

					simpleContainers := make([]SimpleContainer, len(containers))
					for i, c := range containers {
						simpleContainers[i] = SimpleContainer{
							ID:     c.ID[:12],
							Names:  c.Names,
							Image:  c.Image,
							State:  c.State,
							Status: c.Status,
						}
					}

					output, err := json.Marshal(simpleContainers)
					if err != nil {
						return "", fmt.Errorf("failed to marshal container list: %w", err)
					}

					return string(output), nil
				},
			},
			{
				Name:        "docker_startContainer",
				Description: t("TOOL_DOCKER_START_CONTAINER_DESCRIPTION", "Starts a stopped Docker container."),
				InputSchema: jsonschema.Reflect(&ContainerActionInput{}),
				Run: func(ctx context.Context, input any) (string, error) {
					args, ok := input.(*ContainerActionInput)
					if !ok {
						return "", fmt.Errorf("internal error: unexpected input type for docker_startContainer")
					}
					if args.ContainerID == "" {
						return "", fmt.Errorf("containerID cannot be empty")
					}

					cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
					if err != nil {
						return "", fmt.Errorf("failed to create docker client: %w", err)
					}
					defer cli.Close()

					if err := cli.ContainerStart(ctx, args.ContainerID, container.StartOptions{}); err != nil {
						return "", fmt.Errorf("failed to start container %s: %w", args.ContainerID, err)
					}

					return fmt.Sprintf("Container %s started successfully.", args.ContainerID), nil
				},
			},
			{
				Name:        "docker_stopContainer",
				Description: t("TOOL_DOCKER_STOP_CONTAINER_DESCRIPTION", "Stops a running Docker container."),
				InputSchema: jsonschema.Reflect(&ContainerActionInput{}),
				Run: func(ctx context.Context, input any) (string, error) {
					args, ok := input.(*ContainerActionInput)
					if !ok {
						return "", fmt.Errorf("internal error: unexpected input type for docker_stopContainer")
					}
					if args.ContainerID == "" {
						return "", fmt.Errorf("containerID cannot be empty")
					}

					cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
					if err != nil {
						return "", fmt.Errorf("failed to create docker client: %w", err)
					}
					defer cli.Close()

					if err := cli.ContainerStop(ctx, args.ContainerID, container.StopOptions{}); err != nil {
						return "", fmt.Errorf("failed to stop container %s: %w", args.ContainerID, err)
					}

					return fmt.Sprintf("Container %s stopped successfully.", args.ContainerID), nil
				},
			},
			{
				Name:        "docker_restartContainer",
				Description: t("TOOL_DOCKER_RESTART_CONTAINER_DESCRIPTION", "Restarts a Docker container."),
				InputSchema: jsonschema.Reflect(&ContainerActionInput{}),
				Run: func(ctx context.Context, input any) (string, error) {
					args, ok := input.(*ContainerActionInput)
					if !ok {
						return "", fmt.Errorf("internal error: unexpected input type for docker_restartContainer")
					}
					if args.ContainerID == "" {
						return "", fmt.Errorf("containerID cannot be empty")
					}

					cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
					if err != nil {
						return "", fmt.Errorf("failed to create docker client: %w", err)
					}
					defer cli.Close()

					if err := cli.ContainerRestart(ctx, args.ContainerID, container.RestartOptions{}); err != nil {
						return "", fmt.Errorf("failed to restart container %s: %w", args.ContainerID, err)
					}

					return fmt.Sprintf("Container %s restarted successfully.", args.ContainerID), nil
				},
			},
		},
	}
}