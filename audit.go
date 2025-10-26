package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"
)

const DefaultLogFile = "audit.log"

// Event represents a single, auditable action in the system.
type Event struct {
	Timestamp    time.Time `json:"timestamp"`
	Role         string    `json:"role"`
	ToolName     string    `json:"toolName"`
	Arguments    any       `json:"arguments"`
	Status       string    `json:"status"` // "SUCCESS" or "FAILURE"
	Result       string    `json:"result"` // Can be output or error message
	Hash         string    `json:"hash"`
	PreviousHash string    `json:"previousHash"`
}

// Logger handles writing tamper-evident audit logs.
type Logger struct {
	mu       sync.Mutex
	file     *os.File
	lastHash string
}

// NewLogger creates or opens an audit log file and prepares it for writing.
func NewLogger(filePath string) (*Logger, error) {
	if filePath == "" {
		filePath = DefaultLogFile
	}

	file, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("could not open audit log file: %w", err)
	}

	logger := &Logger{
		file: file,
	}

	// Initialize with the hash of the last entry in the log
	lastLine, err := logger.readLastLine()
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("could not read last line of audit log: %w", err)
	}

	if lastLine != "" {
		var lastEvent Event
		if err := json.Unmarshal([]byte(lastLine), &lastEvent); err != nil {
			slog.Warn("Could not parse last audit event, starting new chain.", "error", err)
			// If the last line is corrupt, we start a new chain, but this is a sign of a problem.
			logger.lastHash = "0000000000000000000000000000000000000000000000000000000000000000"
		} else {
			logger.lastHash = lastEvent.Hash
		}
	} else {
		// This is a new log file, use a known initial hash
		logger.lastHash = "0000000000000000000000000000000000000000000000000000000000000000"
	}

	slog.Info("Audit logger initialized", "lastHash", logger.lastHash)
	return logger, nil
}

// Log writes a new event to the audit log.
func (l *Logger) Log(role, toolName string, args any, result string, status string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	event := Event{
		Timestamp:    time.Now().UTC(),
		Role:         role,
		ToolName:     toolName,
		Arguments:    args,
		Status:       status,
		Result:       result,
		PreviousHash: l.lastHash,
	}

	// Calculate the hash of the event (without the hash field itself)
	hash, err := event.calculateHash()
	if err != nil {
		return fmt.Errorf("failed to calculate event hash: %w", err)
	}
	event.Hash = hash

	// Marshal the final event and write to file
	eventJSON, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal audit event: %w", err)
	}

	if _, err := l.file.WriteString(string(eventJSON) + "\n"); err != nil {
		return fmt.Errorf("failed to write to audit log: %w", err)
	}

	// Update the last hash
	l.lastHash = event.Hash
	return nil
}

// Close closes the underlying log file.
func (l *Logger) Close() error {
	return l.file.Close()
}

// calculateHash computes the SHA256 hash of an event.
func (e *Event) calculateHash() (string, error) {
	// Create a temporary event without the hash to ensure consistent hashing
	tempEvent := *e
	tempEvent.Hash = ""

	eventBytes, err := json.Marshal(tempEvent)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(eventBytes)
	return hex.EncodeToString(hash[:]), nil
}

// readLastLine finds the last valid line in the log file.
// This implementation is optimized to read from the end of the file,
// avoiding reading the entire file into memory.
func (l *Logger) readLastLine() (string, error) {
	fi, err := l.file.Stat()
	if err != nil {
		return "", err
	}

	fileSize := fi.Size()
	if fileSize == 0 {
		return "", io.EOF // File is empty
	}

	// Read a chunk from the end of the file. 4096 bytes should be enough for several log lines.
	const chunkSize = 4096
	readSize := chunkSize
	if fileSize < chunkSize {
		readSize = int(fileSize)
	}

	buf := make([]byte, readSize)
	_, err = l.file.ReadAt(buf, fileSize-int64(readSize))
	if err != nil && err != io.EOF {
		return "", err
	}

	// Find the last non-empty line in the buffer
	lines := bytes.Split(bytes.TrimRight(buf, "\n"), []byte("\n"))
	if len(lines) > 0 {
		lastLine := string(lines[len(lines)-1])
		// If we read a partial chunk from the end, the first line might be incomplete.
		// But the last full line will be correct.
		if lastLine != "" {
			return lastLine, nil
		}
		// If the very last line was empty, try the one before it.
		if len(lines) > 1 {
			return string(lines[len(lines)-2]), nil
		}
	}

	return "", io.EOF // No valid line found
}
