package vector

import "context"

// Document representa una unidad indexable en el vector store: típicamente
// un chunk de texto (no el archivo completo) con su embedding asociado y
// metadata arbitraria para filtrado y trazabilidad.
type Document struct {
	// ID identificador único del documento/chunk (hash del contenido, UUID, o path+offset).
	ID string
	// Content texto plano que fue embeddeado; es lo que se retorna al LLM en la fase de augment.
	Content string
	// Metadata pares clave/valor arbitrarios (source, chunk_index, timestamp, etc.);
	// se persiste como jsonb en Postgres y sirve para filtrar en Query o para borrar por fuente.
	Metadata map[string]string
	// Embedding representación vectorial del Content generada por el modelo de embeddings;
	// su longitud debe coincidir con la dimensión declarada en la columna vector(N) del store.
	Embedding []float32
}

type Result struct {
	Document
	Score float32 // representa la similitud o relevancia del documento con respecto a la consulta de busqueda.
}

type Store interface {
	Upsert(ctx context.Context, docs []Document) error                          // Upsert agrega o actualiza documentos el store de vectores.
	Query(ctx context.Context, embedding []float32, topK int) ([]Result, error) // Query realiza una busqueda en el store de vectores y devuelve los documentos mas relevantes segun la consulta.
	Delete(ctx context.Context, ids []string) error                             // Delete elimina documentos del store de vectores segun sus IDs.
	DeleteBySource(ctx context.Context, source string) error                    // DeleteBySource elimina documentos del store de vectores segun su fuente
	Close() error                                                               // Close cierra la conexion con el store de vectores y libera recursos.
}
