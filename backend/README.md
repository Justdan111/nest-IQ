# NestIQ API

Needs Go 1.27, Docker and sqlc.

```sh
docker compose up -d --build      # Postgres, migrations, API on :8080
curl localhost:8080/healthz       # {"status":"ok"}
curl localhost:8080/readyz        # {"status":"ready"}
docker compose logs -f api
docker compose down               # add -v to also delete the local database
```

## Settings

`DATABASE_URL` and `JWT_SECRET` (at least 32 characters) are required; `PORT` defaults to 8080. Compose sets local values.

`CLIENT_IP_HEADER` names the header in which the hosting proxy puts the caller's address, such as `CF-Connecting-IP` on Render. Rate limits depend on it. Leave it empty when there is no proxy, and set it only if the proxy replaces whatever the caller sent.

`/api migrate` applies the migrations built into the program, then exits. Run it before each deploy. [`render.yaml`](../render.yaml) does this on Render. For a deployed API, make the secret with `openssl rand -hex 32`.

## Tests

```sh
go vet ./...
TEST_DATABASE_URL='postgres://nestiq:nestiq@localhost:5432/nestiq?sslmode=disable' go test -race ./...
```

Each database test creates its own temporary database, so your local data is not touched. Without `TEST_DATABASE_URL` they are skipped.

## Changing the database

1. Add `db/migrations/0000N_name.sql` with `-- +goose Up` and `-- +goose Down`. Never edit one that has been shared.
2. Apply it: `docker compose run --rm migrate up`
3. Write queries in `db/queries/`, then run `sqlc generate`. Do not edit `*.sql.go`, `db.go` or `models.go` in `internal/store`.
