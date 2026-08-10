package app

import (
	"context"
	"log"
	"os"
	"rag-course/chat"
	"rag-course/config"
	"rag-course/ingest"
	"rag-course/llm"
	"rag-course/rag"
	"rag-course/vector"
	"rag-course/vector/pgvector"
	"sync"
)

func Run(parent context.Context, cfg config.Config) error {
	logger := log.New(os.Stderr, "[rag] ", log.LstdFlags)

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	client := llm.New(cfg) // inicializo el cliente de LLM con la configuración proporcionada para las llamadas a la API de OpenAI.

	embeder := llm.NewEmbedder(cfg) // inicializo el cliente de LLM tipo embeder llm.New y llm.NewEmbedder usan la mismam configuracion con distintas .env

	store, err := openStore(ctx, cfg)
	if err != nil {
		logger.Printf("vector store disabled: %v", err)
	}

	var wg sync.WaitGroup
	if store != nil {
		wg.Go(func() {
			opts := ingest.Options{
				SourceDir:    cfg.IngestDir,
				ProcessedDir: cfg.ProcessedDir,
			}
			if err := ingest.Watch(ctx, opts, embeder, store, logger); err != nil && ctx.Err() == nil {
				logger.Printf("wather stopped: %v", err)
			}
		})
		logger.Printf("wathing %s for new documents", cfg.IngestDir)
	}

	if store != nil {
		defer store.Close()
		logger.Printf("vector store ready")
	}

	var retriever *rag.Retriever
	if store != nil {
		retriever = rag.NewRetriever(embeder, store, rag.Option{
			TopK:     5,
			Rewriter: rag.NewRewriter(client),
		})
	}

	// RUNREPL (Read-Eval-Print Loop) se encarga de iniciar un bucle interactivo en la terminal,
	// donde el usuario puede ingresar mensajes y recibir respuestas generadas por el modelo de lenguaje.
	// Se le pasa el contexto, el cliente de LLM y las opciones de configuración, incluyendo la ruta al archivo de prompt del sistema.
	replErr := chat.RunREPL(ctx, client, retriever, chat.Options{
		SysdtemPromptFile: cfg.SystemPromptFile,
	})

	cancel()
	wg.Wait()
	return replErr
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
