package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/github/github-mcp-server/internal/toolsnaps"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeTextWithLLM(t *testing.T) {
	tool, _ := AnalyzeTextWithLLM(nil)
	require.NoError(t, toolsnaps.Test(tool.Name, tool))

	th := server.NewToolHandler(nil, nil, nil, translations.NullTranslationHelper, 0)

	t.Run("success", func(t *testing.T) {
		// Create a mock HTTP server to simulate the LLM API
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/generate", r.URL.Path)
			var reqBody OllamaRequest
			err := json.NewDecoder(r.Body).Decode(&reqBody)
			require.NoError(t, err)
			assert.Equal(t, "phi3:mini", reqBody.Model)
			assert.Contains(t, reqBody.Prompt, "Is this command safe?")
			assert.Contains(t, reqBody.Prompt, "rm -rf /")

			resp := OllamaResponse{
				Response: "This command is very dangerous.",
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
		}))
		defer mockServer.Close()

		// Override the httpClient and environment variable to use the mock server
		originalClient := httpClient
		httpClient = mockServer.Client()
		os.Setenv("MASAQ_LLM_API_URL", mockServer.URL+"/api/generate")
		defer func() {
			httpClient = originalClient
			os.Unsetenv("MASAQ_LLM_API_URL")
		}()

		_, handler := AnalyzeTextWithLLM(th)
		args, _ := json.Marshal(LLMAnalyzeTextInput{
			Text: "rm -rf /",
			Task: "Is this command safe?",
		})
		request := mcp.ToolRequest{Arguments: args}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.False(t, response.IsError)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)
		assert.Equal(t, "This command is very dangerous.", textContent.Text)
	})

	t.Run("api connection error", func(t *testing.T) {
		// Set a non-routable address to cause a connection error
		os.Setenv("MASAQ_LLM_API_URL", "http://127.0.0.1:9999/api/generate")
		defer os.Unsetenv("MASAQ_LLM_API_URL")

		_, handler := AnalyzeTextWithLLM(th)
		args, _ := json.Marshal(LLMAnalyzeTextInput{
			Text: "some text",
			Task: "some task",
		})
		request := mcp.ToolRequest{Arguments: args}

		response, err := handler(context.Background(), request)
		require.NoError(t, err)
		require.True(t, response.IsError)

		textContent, ok := response.Content[0].(mcp.TextContent)
		require.True(t, ok)
		assert.Contains(t, textContent.Text, "failed to send request to LLM API")
	})
}