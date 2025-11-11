package llm_local

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	llama "github.com/go-skynet/go-llama.cpp"
	"github.com/masaq-io/masaq-mcp-server/server"
	"github.com/masaq-io/masaq-mcp-server/server/types"
)

// LLMLocalToolset provides tools for local Small Language Model (SLM) inference.
type LLMLocalToolset struct {
	config    *server.Config
	local_llm *llama.LLama
}

// New creates a new LLMLocalToolset.
func New(config *server.Config) (server.Toolset, error) {
	ts := &LLMLocalToolset{
		config: config,
	}

	// Si le chemin du modèle n'est pas configuré, le toolset sera disponible mais inopérant.
	if ts.config.SLMModelPath == "" {
		log.Println("Local SLM model path not configured (MASAQ_SLM_MODEL_PATH). The llm_local toolset will be disabled.")
		return ts, nil
	}

	// Configuration des paramètres du modèle à partir de la configuration du serveur.
	params := llama.DefaultOptions
	params.Model = config.SLMModelPath
	if config.SLMContextSize > 0 {
		params.ContextSize = config.SLMContextSize
	}
	params.Embeddings = config.SLMEmbeddingsEnabled

	log.Printf("Loading local SLM model from: %s", config.SLMModelPath)
	llm, err := llama.New(params)
	if err != nil {
		// Fournit une erreur plus descriptive si le chargement échoue.
		return nil, fmt.Errorf("failed to load local SLM model: %w. Please ensure the model file is valid and all required shared libraries (e.g., OpenBLAS) are installed", err)
	}
	ts.local_llm = llm
	log.Printf("Local SLM model loaded successfully. Embeddings support: %v", config.SLMEmbeddingsEnabled)

	return ts, nil
}

// Tools returns the tools provided by the LLMLocalToolset.
func (ts *LLMLocalToolset) Tools() map[string]server.Tool {
	return map[string]server.Tool{
		"llm_local_analyzeText": {
			Func:        ts.analyzeText,
			Description: "Analyzes provided text using the local Small Language Model (SLM) and returns a response. Can also generate embeddings.",
			Args: map[string]server.ToolArg{
				"text": {
					Description: "The text to be analyzed or processed by the SLM.",
					Type:        server.ArgTypeString,
					Required:    true,
				},
				"task": {
					Description: "A specific instruction or question for the SLM to perform on the text.",
					Type:        server.ArgTypeString,
					Required:    false,
				},
			},
		},
	}
}

// analyzeText performs text analysis using the local SLM.
func (ts *LLMLocalToolset) analyzeText(args map[string]any) (any, *types.EmbeddingMetadata, error) {
	text, ok := args["text"].(string)
	if !ok {
		return nil, nil, fmt.Errorf("missing or invalid 'text' argument")
	}
	task, _ := args["task"].(string) // Optional task

	fullPrompt := text
	if task != "" {
		fullPrompt = fmt.Sprintf("%s\n\nTask: %s", text, task)
	}

	// Vérifie si le modèle a été correctement chargé avant de l'utiliser.
	if ts.local_llm == nil {
		return nil, nil, fmt.Errorf("local SLM model is not loaded or configured")
	}

	// Exécute l'inférence pour obtenir une réponse textuelle.
	slmResponse, err := ts.local_llm.Predict(fullPrompt)
	if err != nil {
		return nil, nil, fmt.Errorf("local SLM inference failed: %w", err)
	}

	var embedding *types.EmbeddingMetadata
	if ts.config.SLMEmbeddingsEnabled {
		// Génère les embeddings pour le texte d'entrée original (sans le prompt).
		embeddingsVector, err := ts.local_llm.Embed(text)
		if err != nil {
			// En cas d'échec, on logue une alerte mais on ne bloque pas la réponse principale.
			log.Printf("Warning: Failed to generate embeddings for local SLM analysis: %v", err)
		} else {
			// Crée les métadonnées pour la traçabilité.
			inputHash := sha256.Sum256([]byte(text))
			embedding = &types.EmbeddingMetadata{
				ModelName:    ts.config.SLMModelPath,
				Quantization: ts.config.SLMQuantization,
				InputHash:    hex.EncodeToString(inputHash[:]),
				VectorSize:   len(embeddingsVector),
				Timestamp:    time.Now().UTC(),
			}
		}
	}

	return slmResponse, embedding, nil
}
