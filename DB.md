# DB.md — Almacén de vectores (PostgreSQL + pgvector)

## Propósito

Tabla única que materializa el almacén de vectores del pipeline RAG:
`content` es el chunk, `embedding` su posición en el espacio semántico,
`metadata` el contexto filtrable, y el índice HNSW la estructura que hace
tratable la búsqueda por similitud.

## Esquema

```sql
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE documents (
    id         text PRIMARY KEY,
    content    text NOT NULL,
    metadata   jsonb NOT NULL DEFAULT '{}'::jsonb,
    embedding  vector(768) NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE INDEX documents_embedding_idx
    ON documents USING hnsw (embedding vector_cosine_ops);
```

## Decisiones y contratos

### `id text` (PK generada en ingestión)
Los IDs los produce el pipeline de ingestión (hash del contenido o
`documento#chunk_N`), no un serial de la base. Permite idempotencia:
re-ingestar el mismo chunk hace upsert, no duplica.

### `content text`
El chunk en texto plano, tal como se embebió. Es lo que se inyecta como
contexto en el prompt tras el retrieval. Invariante: `content` y
`embedding` deben corresponder siempre al mismo texto — si se edita el
contenido, se re-embebe.

### `metadata jsonb`
Contexto del chunk que no es texto ni vector: fuente, página, sección,
tags, fecha. Es jsonb (no columnas fijas) porque el shape varía por tipo
de fuente y porque es consultable:

```sql
-- filtro relacional + búsqueda vectorial en la misma query
SELECT id, content
FROM documents
WHERE metadata->>'source' = 'manual.pdf'
ORDER BY embedding <=> $1
LIMIT 5;
```

Esta combinación (metadata filtering) es la ventaja de pgvector sobre un
vector store puro. `DEFAULT '{}'` evita NULLs: chunk sin metadata tiene
objeto vacío y el código no chequea nulls.

Pendiente si el filtrado se vuelve frecuente o la tabla crece:

```sql
CREATE INDEX documents_metadata_idx ON documents USING gin (metadata);
```

### `embedding vector(768)` — CONTRATO CRÍTICO
La dimensión 768 no es configurable a gusto: **es la dimensión de salida
del modelo de embeddings**. Referencias:

| Modelo | Dimensión |
|---|---|
| nomic-embed-text (Ollama) | 768 |
| BERT-base / sentence-transformers base | 768 |
| text-embedding-3-small (OpenAI) | 1536 |
| text-embedding-3-large (OpenAI) | 3072 |

Reglas duras:
1. Insertar un vector de otra dimensión falla en el INSERT (bien: falla
   temprano).
2. **No mezclar modelos.** Query embebida con modelo A contra chunks del
   modelo B no da resultados malos: da resultados sin sentido (espacios
   vectoriales distintos).
3. Cambiar de modelo de embeddings = re-embeber toda la tabla y
   recrear la columna con la dimensión nueva.

Modelo en uso en este proyecto: `<completar>` (dim 768).

### Índice `hnsw` + `vector_cosine_ops`
Dos decisiones en una:

- **`vector_cosine_ops`**: ordena por distancia coseno. El operador es
  `<=>` y devuelve *distancia* (1 − similitud), por eso las queries
  ordenan ascendente. Alternativas: `vector_l2_ops` (euclidiana),
  `vector_ip_ops` (producto interno). Coseno es el default correcto para
  embeddings de texto: compara dirección, ignora magnitud.
- **Regla dura**: el operador de la query debe coincidir con los ops del
  índice (`<=>` con cosine_ops). Si no coinciden, Postgres ignora el
  índice y hace scan secuencial silenciosamente. Verificar con
  `EXPLAIN ANALYZE` que el plan use el índice.
- **`hnsw`**: búsqueda aproximada (ANN) sobre grafo jerárquico
  navegable. Trade-off: recall < 100% (puede omitir algún vecino
  verdadero) a cambio de búsqueda ~logarítmica; índice más pesado y
  lento de construir que IVFFlat, pero no requiere datos precargados y
  degrada mejor. Default correcto para este volumen.

## Query de retrieval de referencia

```sql
SELECT id, content, metadata,
       1 - (embedding <=> $1) AS similarity
FROM documents
ORDER BY embedding <=> $1
LIMIT $2;
```

`$1`: embedding de la query del usuario (mismo modelo que la tabla).
`$2`: top-k.

## Errores conocidos y su causa

| Síntoma | Causa |
|---|---|
| `expected 768 dimensions, not N` en INSERT | Modelo de embeddings distinto al del DDL |
| Retrieval devuelve resultados incoherentes | Query y chunks embebidos con modelos distintos |
| Queries lentas con tabla grande | Operador de query no coincide con ops del índice (scan secuencial), o falta índice GIN para filtros de metadata |
| Índice HNSW tarda mucho en crearse | Comportamiento esperado con volumen alto; crear el índice después de la carga masiva inicial |