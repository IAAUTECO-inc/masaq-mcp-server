package ghmcp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"masaq-mcp-server/pkg/audit"
	mcplog "masaq-mcp-server/pkg/log"
	"masaq-mcp-server/pkg/rbac"
	"masaq-mcp-server/pkg/system"
	"masaq-mcp-server/pkg/toolsets"
	"masaq-mcp-server/pkg/translations"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type MCPServerConfig struct {
	// Version of the server
	Version string

	// EnabledToolsets is a list of toolsets to enable
	// See: https://github.com/github/github-mcp-server?tab=readme-ov-file#tool-configuration
	EnabledToolsets []string

	// Whether to enable dynamic toolsets
	// See: https://github.com/github/github-mcp-server?tab=readme-ov-file#dynamic-tool-discovery
	DynamicToolsets bool

	// ReadOnly indicates if we should only offer read-only tools
	ReadOnly bool

	// Translator provides translated text for the server tooling
	Translator translations.TranslationHelperFunc

	// Content window size
	ContentWindowSize int
}

func wrapToolsets(tsg *toolsets.ToolsetGroup, rbacManager *rbac.Manager, auditLogger *audit.Logger, getRole func() string) {
	for _, toolset := range tsg.Toolsets {
		for _, tool := range toolset.GetAvailableTools() {
			originalRun := tool.Handler
			toolName := tool.Tool.Name // Capture tool name

			tool.Handler = func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
				currentRole := getRole()
				// RBAC Check
				if !rbacManager.Can(currentRole, toolName) {
					err := fmt.Errorf("access denied: role '%s' is not permitted to use tool '%s'", currentRole, toolName)
					// Log the denied access attempt
					_ = auditLogger.Log(currentRole, toolName, request.Arguments, err.Error(), "DENIED")
					return mcp.NewToolResultError(err.Error()), nil
				}

				result, err := originalRun(ctx, request)
				if err != nil {
					// Log failure
					_ = auditLogger.Log(currentRole, toolName, request.Arguments, err.Error(), "FAILURE")
					return result, err
				}

				var resultText string
				if result != nil && len(result.Content) > 0 {
					if textContent, ok := result.Content[0].(mcp.TextContent); ok {
						resultText = textContent.Text
					}
				}

				// Log success
				_ = auditLogger.Log(currentRole, toolName, request.Arguments, resultText, "SUCCESS")
				return result, nil
			}
		}
	}
}

func parseTokenRoles() (map[string]string, error) {
	tokenRoleMap := make(map[string]string)
	tokensEnv := os.Getenv("MASAQ_TOKENS")
	if tokensEnv == "" {
		// For backward compatibility and simple setup, use MASAQ_AUTH_TOKEN as admin
		adminToken := os.Getenv("MASAQ_AUTH_TOKEN")
		if adminToken != "" {
			slog.Warn("Using legacy MASAQ_AUTH_TOKEN. Consider switching to MASAQ_TOKENS for role-based access.")
			tokenRoleMap[adminToken] = "admin"
		} else {
			return nil, fmt.Errorf("security error: no tokens configured. Set MASAQ_TOKENS or MASAQ_AUTH_TOKEN")
		}
	} else {
		pairs := strings.Split(tokensEnv, ",")
		for _, pair := range pairs {
			parts := strings.SplitN(strings.TrimSpace(pair), ":", 2)
			if len(parts) == 2 {
				role := strings.TrimSpace(parts[0])
				token := strings.TrimSpace(parts[1])
				tokenRoleMap[token] = role
			}
		}
	}
	return tokenRoleMap, nil
}

const stdioServerLogPrefix = "stdioserver"

func NewMCPServer(cfg MCPServerConfig) (*server.MCPServer, error) {
	// Load RBAC manager
	rbacManager, err := rbac.NewManager("rbac.json")
	if err != nil {
		return nil, fmt.Errorf("failed to initialize rbac manager: %w", err)
	}
	tokenRoleMap, err := parseTokenRoles()
	if err != nil {
		return nil, err
	}

	var currentRole string // This holds the role for the current session. Acceptable for stdio server.

	authHook := func(_ context.Context, _ any, message *mcp.InitializeRequest) error {
		var clientToken string
		if opts, ok := message.Params.InitializationOptions.(map[string]interface{}); ok {
			if token, ok := opts["authToken"].(string); ok {
				clientToken = token
			}
		}

		role, ok := tokenRoleMap[clientToken]
		if !ok {
			// This is a critical security failure. Return an error to terminate initialization.
			slog.Error("Client authentication failed. Invalid or missing token.")
			return fmt.Errorf("client authentication failed: invalid or missing token")
		}

		slog.Info("Client authenticated successfully.", "role", role)
		currentRole = role
		return nil
	}

	hooks := &server.Hooks{
		OnBeforeInitialize: []server.OnBeforeInitializeFunc{authHook},
	}

	// Create a new server instance with our authentication hook.
	ghServer := server.NewServer(cfg.Version, server.WithHooks(hooks))

	// Initialize the audit logger
	auditLogger, err := audit.NewLogger(os.Getenv("MASAQ_AUDIT_LOG_FILE"))
	if err != nil {
		return nil, fmt.Errorf("failed to initialize audit logger: %w", err)
	}

	enabledToolsets := cfg.EnabledToolsets

	// This is where we pivot from a GitHub server to a local system security server.
	// We create our own ToolsetGroup and add our custom toolsets.
	tsg := toolsets.NewToolsetGroup(cfg.ReadOnly)
	tsg.AddToolset(system.SecurityToolset(cfg.Translator))
	tsg.AddToolset(system.SystemToolset(cfg.Translator))
	tsg.AddToolset(system.PostgresToolset(cfg.Translator))
	tsg.AddToolset(system.LLMToolset(cfg.Translator))
	tsg.AddToolset(system.FilesystemToolset(cfg.Translator))
	tsg.AddToolset(system.DockerToolset(cfg.Translator))
	tsg.AddToolset(system.AuditToolset(cfg.Translator))

	// Wrap all tool runs with the audit logger and RBAC check
	wrapToolsets(tsg, rbacManager, auditLogger, func() string { return currentRole })

	err = tsg.EnableToolsets(enabledToolsets)
	if err != nil {
		return nil, fmt.Errorf("failed to enable toolsets: %w", err)
	}

	// Register all mcp functionality with the server
	tsg.RegisterAll(ghServer)

	return ghServer, nil
}

type StdioServerConfig struct {
	MCPServerConfig

	// ExportTranslations indicates if we should export translations
	// See: https://github.com/github/github-mcp-server?tab=readme-ov-file#i18n--overriding-descriptions
	ExportTranslations bool

	// EnableCommandLogging indicates if we should log commands
	EnableCommandLogging bool

	// Path to the log file if not stderr
	LogFilePath string
}

// RunStdioServer is not concurrent safe.
func RunStdioServer(cfg StdioServerConfig) error {
	// Create app context
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Apply OS-specific sandboxing if available (e.g., pledge/unveil on OpenBSD)
	system.ApplySandbox()

	// The server must be started with auth tokens for security.
	if os.Getenv("MASAQ_TOKENS") == "" && os.Getenv("MASAQ_AUTH_TOKEN") == "" {
		return fmt.Errorf("server security error: no tokens configured. The server must be started with the MASAQ_TOKENS or MASAQ_AUTH_TOKEN environment variable set")
	}

	t, dumpTranslations := translations.TranslationHelper()

	ghServer, err := NewMCPServer(cfg.MCPServerConfig)
	if err != nil {
		return fmt.Errorf("failed to create MCP server: %w", err)
	}

	stdioServer := server.NewStdioServer(ghServer)

	var slogHandler slog.Handler
	var logOutput *os.File
	if cfg.LogFilePath != "" {
		file, err := os.OpenFile(cfg.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return fmt.Errorf("failed to open log file: %w", err)
		}
		logOutput = file
		slogHandler = slog.NewTextHandler(logOutput, &slog.HandlerOptions{Level: slog.LevelDebug})
	} else {
		logOutput = os.Stderr
		slogHandler = slog.NewTextHandler(logOutput, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	logger := slog.New(slogHandler)
	logger.Info("starting server", "version", cfg.Version, "dynamicToolsets", cfg.DynamicToolsets, "readOnly", cfg.ReadOnly)
	stdioServer.SetErrorLogger(slog.NewLogLogger(slogHandler, slog.LevelError))

	if cfg.ExportTranslations {
		// Once server is initialized, all translations are loaded
		dumpTranslations()
	}

	// Start listening for messages
	errC := make(chan error, 1)
	go func() {
		in, out := os.Stdin, os.Stdout

		if cfg.EnableCommandLogging {
			loggedIO := mcplog.NewIOLogger(in, out, logger)
			in, out = loggedIO, loggedIO
		}

		errC <- stdioServer.Listen(ctx, in, out)
	}()

	// Output github-mcp-server string
	_, _ = fmt.Fprintf(os.Stderr, "GitHub MCP Server running on stdio\n")

	// Wait for shutdown signal
	select {
	case <-ctx.Done():
		logger.Info("shutting down server", "signal", "context done")
	case err := <-errC:
		if err != nil {
			logger.Error("error running server", "error", err)
			return fmt.Errorf("error running server: %w", err)
		}
	}

	return nil
}
