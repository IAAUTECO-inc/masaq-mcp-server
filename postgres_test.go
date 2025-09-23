package system

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/github/github-mcp-server/internal/toolsnaps"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/jackc/pgx/v5"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/pashagolub/pgxmock/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsReadOnlyQuery(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  bool
	}{
		{"valid select", "SELECT * FROM users", true},
		{"valid select with spaces", "  SELECT id, name FROM products WHERE id = 1;  ", true},
		{"valid select lowercase", "select * from users", true},
		{"with clause", "WITH regional_sales AS (SELECT region, SUM(amount) AS total_sales FROM orders GROUP BY region) SELECT * FROM regional_sales", true},
		{"invalid insert", "INSERT INTO users (name) VALUES ('test')", false},
		{"invalid update", "UPDATE users SET name = 'new' WHERE id = 1", false},
		{"invalid delete", "DELETE FROM users WHERE id = 1", false},
		{"invalid drop", "DROP TABLE users", false},
		{"select with forbidden keyword in string", "SELECT 'sneaky -- UPDATE --' as col FROM users", true},
		{"select with forbidden keyword as part of name", "SELECT * FROM created_users", true},
		{"select with forbidden keyword with space", "SELECT * FROM users; UPDATE users SET name = 'hacked'", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isReadOnlyQuery(tt.query); got != tt.want {
				t.Errorf("isReadOnlyQuery() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExecutePostgresQuery(t *testing.T) {
	tool, _ := ExecutePostgresQuery(nil)
	require.NoError(t, toolsnaps.Test(tool.Name, tool))

	th := server.NewToolHandler(nil, nil, nil, translations.NullTranslationHelper, 0)

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewConn()
		require.NoError(t, err)
		defer mock.Close(context.Background())

		// Replace the real connect function with our mock
		pgxConnect = func(ctx context.Context, connString string) (*pgx.Conn, error) {
			return mock, nil
		}
		defer func() { pgxConnect = pgx.Connect }()

		query := "SELECT id, name FROM users"
		rows := mock.NewRows([]string{"id", "name"}).
			AddRow(1, "Alice").
			AddRow(2, "Bob")

		mock.ExpectQuery(query).WillReturnRows(rows)

		_, handler := ExecutePostgresQuery(th)
		args, _ := json.Marshal(PostgresQueryInput{Query: query})
		request := mcp.ToolRequest{Arguments: args}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.False(t, response.IsError)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)

		var results []map[string]interface{}
		err = json.Unmarshal([]byte(textContent.Text), &results)
		require.NoError(t, err)

		require.Len(t, results, 2)
		assert.Equal(t, float64(1), results[0]["id"]) // JSON unmarshals numbers to float64
		assert.Equal(t, "Alice", results[0]["name"])

		// we make sure that all expectations were met
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query is not read-only", func(t *testing.T) {
		_, handler := ExecutePostgresQuery(th)
		query := "UPDATE users SET name = 'hacked'"
		args, _ := json.Marshal(PostgresQueryInput{Query: query})
		request := mcp.ToolRequest{Arguments: args}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.True(t, response.IsError)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)
		assert.Contains(t, textContent.Text, "query is not read-only")
	})

	t.Run("connection fails", func(t *testing.T) {
		connectErr := errors.New("failed to connect")
		pgxConnect = func(ctx context.Context, connString string) (*pgx.Conn, error) {
			return nil, connectErr
		}
		defer func() { pgxConnect = pgx.Connect }()

		_, handler := ExecutePostgresQuery(th)
		query := "SELECT 1"
		args, _ := json.Marshal(PostgresQueryInput{Query: query})
		request := mcp.ToolRequest{Arguments: args}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.True(t, response.IsError)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)
		assert.Contains(t, textContent.Text, "unable to connect to database")
	})
}