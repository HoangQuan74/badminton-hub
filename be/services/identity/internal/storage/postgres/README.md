# Identity PostgreSQL storage

This directory owns the Identity persistence boundary:

- `schema/migrations/`: versioned schema changes for the `identity` schema.
- `schema/seed/`: local development data only.
- `query/`: handwritten SQL separated by domain module and consumed by sqlc.
- `generated/sqlc/`: generated pgx code; do not edit manually.
- `transaction/`: shared transaction lifecycle for Identity repositories.

Resource implementations live in `internal/repository/postgres/<module>`,
outside this storage directory. They implement domain ports and convert SQLC
rows to local models. Shared persistence helpers have real consumers across
those implementations; snapshot reads accept transaction-bound queries.

Repositories bind feature queries with `queries.WithTx(tx)` inside
`WithinTransaction`. Domain services decide workflow order through transaction
ports; repository implementations own the database transaction mechanics.
