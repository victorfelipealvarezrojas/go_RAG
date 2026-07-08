package vector

import "context"

type Document struct {
	ID        string
	Content   string
	Metadata  map[string]string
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
