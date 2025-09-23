package system

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/invopop/jsonschema"
	"github.com/jackc/pgx/v5"
)

// For mocking in tests
var pgxConnect = pgx.Connect

// PostgresQueryInput defines the input for the postgres_executeQuery tool.
type PostgresQueryInput struct {
	Query string `json:"query" jsonschema:"description=The read-only SQL query to execute.,required"`
}

// isReadOnlyQuery performs a basic check to ensure the query is likely read-only.
// IMPORTANT: This is a basic security measure and may not be foolproof.
// For production, use a dedicated read-only database user.
func isReadOnlyQuery(query string) bool {
	trimmedQuery := strings.TrimSpace(strings.ToUpper(query))
	if !strings.HasPrefix(trimmedQuery, "SELECT") && !strings.HasPrefix(trimmedQuery, "WITH") {
		return false
	}

	// A simple blocklist of keywords that modify data.
	forbiddenKeywords := []string{"INSERT", "UPDATE", "DELETE", "REPLACE", "CREATE", "DROP", "TRUNCATE", "ALTER", "GRANT", "REVOKE"}

	for _, keyword := range forbiddenKeywords {
		if strings.Contains(trimmedQuery, " "+keyword+" ") {
			return false
		}
	}

	return true
}

// ExecutePostgresQuery allows executing a read-only SQL query on a PostgreSQL database.
// Connection details must be provided via environment variables (e.g., DATABASE_URL or PGHOST, PGUSER, etc.).
func ExecutePostgresQuery(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	return mcp.Tool{
			Name:        "postgres_executeQuery",
			Description: "Executes a read-only SQL query on a PostgreSQL database. Connection details are read from environment variables.",
			InputSchema: jsonschema.Reflect(&PostgresQueryInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			var args PostgresQueryInput
			if err := json.Unmarshal(request.Arguments, &args); err != nil {
				return mcp.NewToolResultError("invalid arguments: %v", err), nil
			}

			if !isReadOnlyQuery(args.Query) {
				return mcp.NewToolResultError("query is not read-only. Only SELECT statements are allowed."), nil
			}

			// pgx automatically uses standard environment variables if connString is empty.
			connString := os.Getenv("DATABASE_URL")
			conn, err := pgxConnect(ctx, connString)
			if err != nil {
				return mcp.NewToolResultError("unable to connect to database: %v", err), nil
			}
			defer conn.Close(ctx)

			rows, err := conn.Query(ctx, args.Query)
			if err != nil {
				return mcp.NewToolResultError("query failed: %v", err), nil
			}
			defer rows.Close()

			results, err := pgx.CollectRows(rows, pgx.RowToMap)
			if err != nil {
				return mcp.NewToolResultError("failed to process query results: %v", err), nil
			}

			if rows.Err() != nil {
				return mcp.NewToolResultError("error iterating rows: %v", rows.Err()), nil
			}

			jsonResult, err := json.Marshal(results)
			if err != nil {
				return nil, th.Errorf(err, "failed to marshal query results")
			}

			return mcp.NewToolResult(mcp.TextContent{
				Text:     string(jsonResult),
				MIMEType: "application/json",
			}), nil
		}
}