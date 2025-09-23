package ghmcp

import (
	"context"
	"fmt"
t	"log"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/github/github-mcp-server/pkg/audit"
	mcplog "github.com/github/github-mcp-server/pkg/log"
	"github.com/github/github-mcp-server/pkg/rbac"
	"github.com/github/github-mcp-server/pkg/system"
	"github.com/github/github-mcp-server/pkg/toolsets"
	"github.com/github/github-mcp-server/pkg/translations"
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

const stdioServerLogPrefix = "stdioserver"

func NewMCPServer(cfg MCPServerConfig) (*server.MCPServer, error) {
	// Load RBAC manager
	rbacManager, err := rbac.NewManager("rbac.json")
	if err != nil {
		return nil, fmt.Errorf("failed to initialize rbac manager: %w", err)
	}

	// Parse tokens from env var MASAQ_TOKENS="admin:token1,auditor:token2"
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

	var currentRole string // This holds the role for the current session. Acceptable for stdio server.

	authHook := func(_ context.Context, _ any, message *mcp.InitializeRequest) {
		var clientToken string
		if opts, ok := message.Params.InitializationOptions.(map[string]interface{}); ok {
			if token, ok := opts["authToken"].(string); ok {
				clientToken = token
			}
		}

		role, ok := tokenRoleMap[clientToken]
		if !ok {
			// This is a critical security failure. We will panic to ensure the server process terminates immediately.
			log.Panic("FATAL: Client authentication failed. Invalid token.")
		}

		slog.Info("Client authenticated successfully.", "role", role)
		currentRole = role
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
	tsg := toolsets.NewToolsetGroup(cfg.Translator)
	tsg.Add(system.SecurityToolset(cfg.Translator))
	tsg.Add(system.SystemToolset(cfg.Translator))
	tsg.Add(system.PostgresToolset(cfg.Translator))
	tsg.Add(system.LLMToolset(cfg.Translator))
	tsg.Add(system.FilesystemToolset(cfg.Translator))
	tsg.Add(system.DockerToolset(cfg.Translator))
	tsg.Add(system.AuditToolset(cfg.Translator))

	// Wrap all tool runs with the audit logger and RBAC check
	for _, toolset := range tsg.Toolsets {
		for _, tool := range toolset.Tools {
			originalRun := tool.Run
			toolName := tool.Name // Capture tool name
			tool.Run = func(ctx context.Context, input any) (string, error) { // This is the new wrapped Run function
				// RBAC Check
				if !rbacManager.Can(currentRole, toolName) {
					err := fmt.Errorf("access denied: role '%s' is not permitted to use tool '%s'", currentRole, toolName)
					// Log the denied access attempt
					_ = auditLogger.Log(currentRole, toolName, input, err.Error(), "DENIED")
					return "", err
				}

				result, err := originalRun(ctx, input)
				if err != nil {
					// Log failure
					_ = auditLogger.Log(currentRole, toolName, input, err.Error(), "FAILURE")
					return result, err
				}
				// Log success
				_ = auditLogger.Log(currentRole, toolName, input, "Execution successful", "SUCCESS")
				return result, nil
			}
		}
	}

	err := tsg.EnableToolsets(enabledToolsets)
	if err != nil {
		return nil, fmt.Errorf("failed to enable toolsets: %w", err)
	}

	// Register all mcp functionality with the server
	tsg.RegisterAll(ghServer)

	return ghServer, nil
}

type StdioServerConfig struct {
	// Version of the server
	Version string

	// EnabledToolsets is a list of toolsets to enable
	// See: https://github.com/github/github-mcp-server?tab=readme-ov-file#tool-configuration
	EnabledToolsets []string

	// Whether to enable dynamic toolsets
	// See: https://github.com/github/github-mcp-server?tab=readme-ov-file#dynamic-tool-discovery
	DynamicToolsets bool

	// ReadOnly indicates if we should only register read-only tools
	ReadOnly bool

	// ExportTranslations indicates if we should export translations
	// See: https://github.com/github/github-mcp-server?tab=readme-ov-file#i18n--overriding-descriptions
	ExportTranslations bool

	// EnableCommandLogging indicates if we should log commands
	EnableCommandLogging bool

	// Path to the log file if not stderr
	LogFilePath string

	// Content window size
	ContentWindowSize int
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

	ghServer, err := NewMCPServer(MCPServerConfig{
		Version:           cfg.Version,
		EnabledToolsets:   cfg.EnabledToolsets,
		DynamicToolsets:   cfg.DynamicToolsets,
		ReadOnly:          cfg.ReadOnly,
		Translator:        t,
		ContentWindowSize: cfg.ContentWindowSize,
	})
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
	stdLogger := log.New(logOutput, stdioServerLogPrefix, 0)
	stdioServer.SetErrorLogger(stdLogger)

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

type apiHost struct {
	baseRESTURL *url.URL
	graphqlURL  *url.URL
	uploadURL   *url.URL
	rawURL      *url.URL
}

func newDotcomHost() (apiHost, error) {
	baseRestURL, err := url.Parse("https://api.github.com/")
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse dotcom REST URL: %w", err)
	}

	gqlURL, err := url.Parse("https://api.github.com/graphql")
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse dotcom GraphQL URL: %w", err)
	}

	uploadURL, err := url.Parse("https://uploads.github.com")
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse dotcom Upload URL: %w", err)
	}

	rawURL, err := url.Parse("https://raw.githubusercontent.com/")
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse dotcom Raw URL: %w", err)
	}

	return apiHost{
		baseRESTURL: baseRestURL,
		graphqlURL:  gqlURL,
		uploadURL:   uploadURL,
		rawURL:      rawURL,
	}, nil
}

func newGHECHost(hostname string) (apiHost, error) {
	u, err := url.Parse(hostname)
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHEC URL: %w", err)
	}

	// Unsecured GHEC would be an error
	if u.Scheme == "http" {
		return apiHost{}, fmt.Errorf("GHEC URL must be HTTPS")
	}

	restURL, err := url.Parse(fmt.Sprintf("https://api.%s/", u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHEC REST URL: %w", err)
	}

	gqlURL, err := url.Parse(fmt.Sprintf("https://api.%s/graphql", u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHEC GraphQL URL: %w", err)
	}

	uploadURL, err := url.Parse(fmt.Sprintf("https://uploads.%s", u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHEC Upload URL: %w", err)
	}

	rawURL, err := url.Parse(fmt.Sprintf("https://raw.%s/", u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHEC Raw URL: %w", err)
	}

	return apiHost{
		baseRESTURL: restURL,
		graphqlURL:  gqlURL,
		uploadURL:   uploadURL,
		rawURL:      rawURL,
	}, nil
}

func newGHESHost(hostname string) (apiHost, error) {
	u, err := url.Parse(hostname)
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHES URL: %w", err)
	}

	restURL, err := url.Parse(fmt.Sprintf("%s://%s/api/v3/", u.Scheme, u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHES REST URL: %w", err)
	}

	gqlURL, err := url.Parse(fmt.Sprintf("%s://%s/api/graphql", u.Scheme, u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHES GraphQL URL: %w", err)
	}

	uploadURL, err := url.Parse(fmt.Sprintf("%s://%s/api/uploads/", u.Scheme, u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHES Upload URL: %w", err)
	}
	rawURL, err := url.Parse(fmt.Sprintf("%s://%s/raw/", u.Scheme, u.Hostname()))
	if err != nil {
		return apiHost{}, fmt.Errorf("failed to parse GHES Raw URL: %w", err)
	}

	return apiHost{
		baseRESTURL: restURL,
		graphqlURL:  gqlURL,
		uploadURL:   uploadURL,
		rawURL:      rawURL,
	}, nil
}

// Note that this does not handle ports yet, so development environments are out.
func parseAPIHost(s string) (apiHost, error) {
	if s == "" {
		return newDotcomHost()
	}

	u, err := url.Parse(s)
	if err != nil {
		return apiHost{}, fmt.Errorf("could not parse host as URL: %s", s)
	}

	if u.Scheme == "" {
		return apiHost{}, fmt.Errorf("host must have a scheme (http or https): %s", s)
	}

	if strings.HasSuffix(u.Hostname(), "github.com") {
		return newDotcomHost()
	}

	if strings.HasSuffix(u.Hostname(), "ghe.com") {
		return newGHECHost(s)
	}

	return newGHESHost(s)
}

type userAgentTransport struct {
	transport http.RoundTripper
	agent     string
}

func (t *userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("User-Agent", t.agent)
	return t.transport.RoundTrip(req)
}

type bearerAuthTransport struct {
	transport http.RoundTripper
	token     string
}

func (t *bearerAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	return t.transport.RoundTrip(req)
}
