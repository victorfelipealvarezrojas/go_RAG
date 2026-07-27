package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	// URL base del proveedor LLM (compatible OpenAI: OpenAI, Groq, Ollama, etc.)
	BaseUrl string
	// Clave de API para autenticar contra el proveedor LLM
	ApiKey string
	// Nombre del modelo de chat/completions (ej. "gpt-4o-mini", "llama-3.1-70b")
	Model string
	// Ruta al archivo con el system prompt que se inyecta en cada conversación
	SystemPromptFile string
	// Cadena de conexión a Postgres con pgvector (ej. "postgres://user:pass@host:5432/db")
	DatabaseURL string
	// Dimensión de los vectores de embedding; debe coincidir con el modelo y con la columna vector(N) en la tabla
	EmbeddingDim int
	// URL base del proveedor de embeddings (puede ser distinto al del LLM: ej. LLM en Groq, embeddings en OpenAI)
	EmbeddingBaseURL string
	// Clave de API para el proveedor de embeddings
	EmbeddingAPIKey string
	// Nombre del modelo de embeddings (ej. "text-embedding-3-small" → 1536 dims)
	EmbeddingModel string
	// Directorio donde se leen los documentos crudos a indexar
	IngestDir string
	// Directorio donde se mueven los documentos una vez procesados (evita reindexar en la siguiente corrida)
	ProcessedDir string
}

func Load() Config {

	_ = godotenv.Load()

	cfg := Config{
		BaseUrl:          os.Getenv("OPENAI_BASE_URL"),
		ApiKey:           os.Getenv("OPENAI_API_KEY"),
		Model:            os.Getenv("OPENAI_MODEL"),
		SystemPromptFile: os.Getenv("SYSTEM_PROMPT_FILE"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		EmbeddingDim:     atoiOr(os.Getenv("EMBEDDING_DIM"), 0),
		EmbeddingBaseURL: os.Getenv("EMBEDDING_BASE_URL"),
		EmbeddingAPIKey:  os.Getenv("EMBEDDING_API_KEY"),
		EmbeddingModel:   os.Getenv("EMBEDDING_MODEL"),
		IngestDir:        os.Getenv("INGEST_DIR"),
		ProcessedDir:     os.Getenv("PROCESSED_DIR"),
	}

	if cfg.BaseUrl == "" {
		cfg.BaseUrl = "https://api.openai.com/v1"
	}

	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}

	if cfg.EmbeddingDim == 0 {
		cfg.EmbeddingDim = 1536
	}

	if cfg.EmbeddingBaseURL == "" {
		cfg.EmbeddingBaseURL = cfg.BaseUrl
		if cfg.EmbeddingAPIKey == "" {
			cfg.EmbeddingAPIKey = cfg.ApiKey
		}
	}

	if cfg.IngestDir == "" {
		cfg.IngestDir = "./documents"
	}

	if cfg.ProcessedDir == "" {
		cfg.IngestDir = "./documents/processed"
	}

	return cfg
}

func atoiOr(s string, fallback int) int {
	if s == "" {
		return fallback
	}

	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}
