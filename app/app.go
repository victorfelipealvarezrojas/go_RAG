package app

import (
	"context"
	"log"
	"os"
	"rag-course/chat"
	"rag-course/config"
	"rag-course/llm"
	"rag-course/vector"
	"rag-course/vector/pgvector"
)

func Run(ctx context.Context, cfg config.Config) error {
	logger := log.New(os.Stderr, "[rag] ", log.LstdFlags)

	client := llm.New(cfg) // inicializo el cliente de LLM con la configuración proporcionada para las llamadas a la API de OpenAI.

	store, err := openStore(ctx, cfg)
	if err != nil {
		logger.Printf("vector store disabled: %v", err)
	}

	if store != nil {
		defer store.Close()
		logger.Printf("vector store ready")
	}

	// RUNREPL (Read-Eval-Print Loop) se encarga de iniciar un bucle interactivo en la terminal,
	// donde el usuario puede ingresar mensajes y recibir respuestas generadas por el modelo de lenguaje.
	// Se le pasa el contexto, el cliente de LLM y las opciones de configuración, incluyendo la ruta al archivo de prompt del sistema.
	return chat.RunREPL(ctx, client, chat.Options{
		SysdtemPromptFile: cfg.SystemPromptFile,
	})
}

// cnn a bd postgres y migracion inicial
func openStore(ctx context.Context, cfg config.Config) (vector.Store, error) {

	if cfg.DatabaseURL == "" {
		return nil, nil
	}

	s, err := pgvector.NewStore(ctx, pgvector.Options{
		DSN:          cfg.DatabaseURL,
		EmbeddingDim: cfg.EmbeddingDim,
	})

	if err != nil {
		return nil, err
	}

	return s, nil
}
