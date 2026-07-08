# DRIVERS.md — Dependencias de base de datos en Go

## Capas

| Capa | Paquete | Tipo | Qué hace | Cuándo usarlo |
|---|---|---|---|---|
| Interfaz estándar | `database/sql` | Stdlib Go | Define el contrato (`sql.DB`, `Query`, `Scan`). No habla con ninguna BD por sí sola. | Siempre que no necesites tipos custom de Postgres. |
| Driver legacy | `github.com/lib/pq` | Tercero | Implementa el protocolo Postgres detrás de `database/sql`. Mantenimiento mínimo. | Proyectos existentes que ya lo usan. No elegirlo para nuevos. |
| Driver moderno | `github.com/jackc/pgx/v5/stdlib` | Tercero | Igual que lib/pq pero activo, más rápido, con soporte de features nuevos. Se registra como driver de `database/sql`. | Proyectos nuevos que usan `database/sql`. |
| API nativa | `github.com/jackc/pgx/v5` / `pgxpool` | Tercero | Habla con Postgres directo, sin pasar por `database/sql`. Acceso a tipos custom (`vector`), COPY, batch, notificaciones. | Cuando necesitas features que `database/sql` no expone (pgvector, LISTEN/NOTIFY). |

## Cómo se conectan

```
Tu código
  │
  ├─ database/sql ──→ lib/pq ──────────→ Postgres   (Greenlight / Alex Edwards)
  │
  ├─ database/sql ──→ pgx/stdlib ──────→ Postgres   (Wallet / proyectos nuevos)
  │
  └─ pgxpool (directo) ───────────────→ Postgres   (RAG / curso Trevor)
```

## Regla de decisión

¿Necesitas tipos custom de Postgres (`vector`, geometría, hstore)?
- **No** → `database/sql` + `pgx/v5/stdlib`. Compatible con sqlc, migrate, ORMs.
- **Sí** → `pgxpool` directo.

En ambos casos, `sql.DB` y `pgxpool` son pools de conexiones.