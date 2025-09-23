package system

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"os"

	"github.com/github/github-mcp-server/pkg/audit"
	"github.com/github/github-mcp-server/pkg/toolsets"
	"github.com/github/github-mcp-server/pkg/translations"
	"github.com/invopop/jsonschema"
	"github.com/mark3labs/mcp-go/mcp"
)

func AuditToolset(t translations.TranslationHelperFunc) toolsets.Toolset {
	return toolsets.Toolset{
		Name: "audit",
		Tools: []*mcp.Tool{
			{
				Name:        "audit_getAndVerifyLog",
				Description: t("TOOL_AUDIT_GET_AND_VERIFY_LOG_DESCRIPTION", "Verifies the cryptographic integrity of the audit log chain and returns all entries if successful."),
				InputSchema: jsonschema.Reflect(&toolsets.NoArgs{}),
				Run: func(ctx context.Context, input any) (string, error) {
					logFile := os.Getenv("MASAQ_AUDIT_LOG_FILE")
					if logFile == "" {
						logFile = audit.DefaultLogFile
					}

					file, err := os.Open(logFile)
					if err != nil {
						return "", fmt.Errorf("could not open audit log for verification: %w", err)
					}
					defer file.Close()

					scanner := bufio.NewScanner(file)
					previousHash := "0000000000000000000000000000000000000000000000000000000000000000"
					lineNumber := 0
					var logLines []string

					for scanner.Scan() {
						lineNumber++
						line := scanner.Text()
						logLines = append(logLines, line)
						var event audit.Event
						if err := json.Unmarshal([]byte(line), &event); err != nil {
							return fmt.Sprintf("TAMPERING DETECTED: Corrupted JSON at line %d: %v", lineNumber, err), nil
						}

						// Check if the chain is broken
						if event.PreviousHash != previousHash {
							return fmt.Sprintf("TAMPERING DETECTED: Hash chain broken at line %d. Expected previous hash %s, but got %s.", lineNumber, previousHash, event.PreviousHash), nil
						}

						// Verify the event's own hash
						tempEvent := event
						tempEvent.Hash = ""
						eventBytes, _ := json.Marshal(tempEvent) // Error can be ignored here as we just unmarshalled it
						calculatedHashBytes := sha256.Sum256(eventBytes)
						calculatedHash := hex.EncodeToString(calculatedHashBytes[:])

						if event.Hash != calculatedHash {
							return fmt.Sprintf("TAMPERING DETECTED: Invalid hash for event at line %d. Content does not match hash.", lineNumber), nil
						}

						// Move to the next link in the chain
						previousHash = event.Hash
					}

					if err := scanner.Err(); err != nil {
						return "", fmt.Errorf("error reading audit log: %w", err)
					}

					jsonArray := "[" + strings.Join(logLines, ",") + "]"
					return jsonArray, nil
				},
			},
		},
	}
}