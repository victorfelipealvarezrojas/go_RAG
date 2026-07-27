package pgvector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"rag-course/vector"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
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

	// parsea la DSN y obtiene la configuración de conexión a PostgreSQL.
	cfg, err := pgxpool.ParseConfig(opt.DSN)
	if err != nil {
		return nil, fmt.Errorf("pgvector: failed to parse DSN: %w", err)
	}

	// asegura que la extensión pgvector esté instalada en la base de datos. Si no lo está, intenta instalarla.
	if err := ensureExtension(ctx, opt.DSN); err != nil {
		return nil, fmt.Errorf("pgvector: failed to ensure pgvector extension: %w", err)
	}

	// Eso registra el tipo vector de pgvector en cada conexión. database/sql no tiene mecanismo para hacer eso
	// — su Scan solo conoce tipos básicos de Go. Sin el registro, un SELECT embedding FROM documents no sabe deserializar el vector y falla.

	// extrae la configuración parseada y le agrega el hook de registro de tipos vectoriales.
	// No puede agregar el hook antes de crear el pool porque necesita la config parseada para modificarla.
	// esto permite que ps pueda codificar y decodificar el tipo vector (embedding) de pgvector en cada conexión del pool.
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}

	// crea el pool real, el definitivo, ya con el hook de AfterConnect incluido.
	// Este es el que va a vivir en Store y servir queries durante toda la vida de la app.
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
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
	// uso pgx debido a que pgxpool no esta inicializado aun, y necesitamos una conexion para ejecutar la query de creacion de extension.
	conn, err := pgx.Connect(ctx, dns)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector")
	return err
}

func (s *Store) Upsert(ctx context.Context, docs []vector.Document) error {
	if len(docs) == 0 {
		return nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pgvector: failed to begin transaction: %w", err)
	}

	defer tx.Rollback(ctx) // rollback en caso de error, si todo va bien se hace commit al final.

	stmt := `
		INSERT INTO documents (id, content, metadata, embedding) 
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET 
			content = EXCLUDED.content, 
			metadata = EXCLUDED.metadata, 
			embedding = EXCLUDED.embedding
	`

	for _, doc := range docs {
		meta, err := marshalMetadata(doc.Metadata)
		if err != nil {
			return fmt.Errorf("pgvector: failed to marshal metadata for document %s: %w", doc.ID, err)
		}

		if _, err = tx.Exec(ctx, stmt, doc.ID, doc.Content, meta, pgvector.NewVector(doc.Embedding)); err != nil {
			return fmt.Errorf("pgvector: failed to upsert document %s: %w", doc.ID, err)
		}
	}

	return tx.Commit(ctx)
}

func (s *Store) Query(ctx context.Context, embedding []float32, topK int) ([]vector.Result, error) {
	if topK <= 0 {
		return nil, errors.New("pgvector: topK must be greater than 0")
	}

	// Query para obtener los documentos más similares al embedding dado, ordenados por distancia (similaridad) ascendente.
	stmt := `
		SELECT id, content, metadata, embedding <=> $1 AS distance
		FROM documents
		ORDER BY embedding <=> $1
		LIMIT $2
	`

	rows, err := s.pool.Query(ctx, stmt, pgvector.NewVector(embedding), topK)
	if err != nil {
		return nil, fmt.Errorf("pgvector: failed to query documents: %w", err)
	}
	defer rows.Close()

	var results []vector.Result
	for rows.Next() {

		var (
			r        vector.Result
			metaRaw  []byte
			distance float64
		)

		if err := rows.Scan(&r.ID, &r.Content, &metaRaw, &distance); err != nil {
			return nil, fmt.Errorf("pgvector: failed to scan row: %w", err)
		}

		if err := unmarshalMetadata(metaRaw, &r.Metadata); err != nil {
			return nil, fmt.Errorf("pgvector: failed to unmarshalMetadata: %w", err)
		}

		r.Score = float32(1 - distance)
		results = append(results, r)
	}

	return results, rows.Err()
}

func (s *Store) Delete(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	_, err := s.pool.Exec(ctx, `delete from documents where id = ANY($1)`, ids)
	return err
}

func (s *Store) Close() error {
	s.pool.Close()
	return nil
}

func (s *Store) DeleteBySource(ctx context.Context, source string) error {
	if source == "" {
		return nil
	}

	_, err := s.pool.Exec(ctx, `delete from documents where metadata->>'source' = $1`, source)
	return err
}

func unmarshalMetadata(meta []byte, dts *map[string]string) error {
	if len(meta) == 0 {
		*dts = nil
		return nil
	}

	return json.Unmarshal(meta, dts)
}

func marshalMetadata(meta map[string]string) ([]byte, error) {
	if len(meta) == 0 {
		return []byte("{}"), nil
	}

	return json.Marshal(meta)
}
