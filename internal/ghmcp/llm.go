package system

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/github/github-mcp-server/pkg/mcp"
	"github.com/github/github-mcp-server/pkg/server"
	"github.com/invopop/jsonschema"
)

// LLMAnalyzeTextInput defines the input for the llm_analyzeText tool.
type LLMAnalyzeTextInput struct {
	Text string `json:"text" jsonschema:"description=The text to be analyzed by the LLM.,required"`
	Task string `json:"task" jsonschema:"description=The analysis task for the LLM (e.g., 'Summarize this log file', 'Is this command safe to execute?').,required"`
}

// OllamaRequest represents the request body for the Ollama API.
type OllamaRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

// OllamaResponse represents a single response object from the (non-streaming) Ollama API.
type OllamaResponse struct {
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"created_at"`
	Response  string    `json:"response"`
	Done      bool      `json:"done"`
}

// For mocking in tests
var httpClient = &http.Client{Timeout: 120 * time.Second}

// AnalyzeTextWithLLM allows analyzing a piece of text using a local LLM.
// The LLM API endpoint is configured via the MASAQ_LLM_API_URL environment variable.
func AnalyzeTextWithLLM(th *server.ToolHandler) (mcp.Tool, mcp.ToolHandler) {
	return mcp.Tool{
			Name:        "llm_analyzeText",
			Description: "Analyzes a given text using a local Large Language Model (LLM). The LLM API endpoint must be configured.",
			InputSchema: jsonschema.Reflect(&LLMAnalyzeTextInput{}),
		},
		func(ctx context.Context, request mcp.ToolRequest) (*mcp.ToolResponse, error) {
			var args LLMAnalyzeTextInput
			if err := json.Unmarshal(request.Arguments, &args); err != nil {
				return mcp.NewToolResultError("invalid arguments: %v", err), nil
			}

			llmApiURL := os.Getenv("MASAQ_LLM_API_URL")
			if llmApiURL == "" {
				// Default to local Ollama endpoint
				llmApiURL = "http://localhost:11434/api/generate"
			}

			llmModel := os.Getenv("MASAQ_LLM_MODEL")
			if llmModel == "" {
				// A sensible default small model
				llmModel = "phi3:mini"
			}

			fullPrompt := args.Task + "\n\n---\n\n" + args.Text

			ollamaReq := OllamaRequest{Model: llmModel, Prompt: fullPrompt, Stream: false}

			reqBody, err := json.Marshal(ollamaReq)
			if err != nil {
				return nil, th.Errorf(err, "failed to marshal LLM request body")
			}

			req, err := http.NewRequestWithContext(ctx, "POST", llmApiURL, bytes.NewBuffer(reqBody))
			if err != nil {
				return nil, th.Errorf(err, "failed to create LLM API request")
			}
			req.Header.Set("Content-Type", "application/json")

			resp, err := httpClient.Do(req)
			if err != nil {
				return mcp.NewToolResultError("failed to send request to LLM API: %v. Is the local LLM server running?", err), nil
			}
			defer resp.Body.Close()

			var ollamaResp OllamaResponse
			if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
				return mcp.NewToolResultError("failed to decode LLM API response: %v", err), nil
			}

			return mcp.NewToolResult(mcp.TextContent{Text: ollamaResp.Response, MIMEType: "text/plain"}), nil
		}
}