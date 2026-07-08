package pgvector

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

type Options struct {
	DSN          string
	EmbeddingDim int // dimensiones del embedding vectorial, debe ser > 0 y su funcion es validar que todos los embeddings insertados tengan la misma cantidad de componentes.
}

type Store struct {
	pool *pgxpool.Pool // pool de conexiones a la base de datos PostgreSQL
}

func NewStore(ctx context.Context, opt Options) (*Store, error) {

	if opt.DSN == "" {
		return nil, errors.New("pgvector: DSN is required")
	}

	if opt.EmbeddingDim <= 0 {
		return nil, errors.New("pgvector: embedding dimension must be greater than 0")
	}

	// crea un primer pool y cfg no se usa como pool de trabajo sino como vehiculo para parsear el DSN en una configuración estructurada
	cfg, err := pgxpool.New(ctx, opt.DSN)
	if err != nil {
		return nil, fmt.Errorf("pgvector: failed to create connection pool: %w", err)
	}

	if err := ensureExtension(ctx, opt.DSN); err != nil {
		return nil, fmt.Errorf("pgvector: failed to ensure pgvector extension: %w", err)
	}

	// Eso registra el tipo vector de pgvector en cada conexión. database/sql no tiene mecanismo para hacer eso
	// — su Scan solo conoce tipos básicos de Go. Sin el registro, un SELECT embedding FROM documents no sabe deserializar el vector y falla.

	// extrae la configuración parseada y le agrega el hook de registro de tipos vectoriales.
	// No puede agregar el hook antes de crear el pool porque necesita la config parseada para modificarla.
	cfg.Config().AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}

	// crea el pool real, el definitivo, ya con el hook de AfterConnect incluido.
	// Este es el que va a vivir en Store y servir queries durante toda la vida de la app.
	pool, err := pgxpool.NewWithConfig(ctx, cfg.Config())
	if err != nil {
		return nil, fmt.Errorf("pgvector: failed to create connection pool with config: %w", err)
	}

	s := &Store{pool: pool}
	if err := s.migrate(ctx, opt.EmbeddingDim); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pgvector: failed to migrate database: %w", err)
	}

	return s, nil
}

func (s *Store) migrate(ctx context.Context, embeddingDim int) error {
	// La dimension debe ser fija: Postgres valida que cada INSERT tenga exactamente
	// esa cantidad de componentes (evita mezclar modelos), y HNSW la requiere para indexar.
	stmts := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS documents (
		id TEXT PRIMARY KEY,
		content TEXT NOT NULL,
		metadata JSONB NOT NULL DEFAULT '{}'::JSONB,
		embedding VECTOR(%d) NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now())
		`, embeddingDim),
		`CREATE INDEX IF NOT EXISTS documents_embedding_idx 
		ON documents USING hnsw (embedding vector_cosine_ops)`,
	}

	for _, q := range stmts {
		if _, err := s.pool.Exec(ctx, q); err != nil {
			return fmt.Errorf("pgvector: failed to execute statement: %q %w", firstLine(q), err)
		}
	}

	return nil
}

func firstLine(s string) string {
	for i, c := range s {
		if c == '\n' {
			return s[:i]
		}
	}
	return s
}

func ensureExtension(ctx context.Context, dns string) error {
	conn, err := pgx.Connect(ctx, dns)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector")
	return err

}
