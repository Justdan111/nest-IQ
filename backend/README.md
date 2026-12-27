# NestIQ API

Needs Go 1.27, Docker and sqlc.

```sh
docker compose up -d --build      # Postgres, migrations, API on :8080
curl localhost:8080/healthz       # {"status":"ok"}
curl localhost:8080/readyz        # {"status":"ready"}
docker compose logs -f api
docker compose down               # add -v to also delete the local database
```

## Tests

```sh
go vet ./...
TEST_DATABASE_URL='postgres://nestiq:nestiq@localhost:5432/nestiq?sslmode=disable' go test -race ./...
```

Without `TEST_DATABASE_URL` the database tests are skipped.

## Changing the database

1. Add `db/migrations/0000N_name.sql` with `-- +goose Up` and `-- +goose Down`. Never edit one that has been shared.
2. Apply it: `docker compose run --rm migrate up`
3. Write queries in `db/queries/`, then run `sqlc generate`. Do not edit `*.sql.go`, `db.go` or `models.go` in `internal/store`.
