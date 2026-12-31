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

`COZYLIFE_IP` is the address of a real CozyLife light, for an API running at home on the same Wi-Fi. Leave it empty on a hosted API. To link the light to an account and start using it:

```sh
export COZYLIFE_IP=192.168.1.20
docker compose run --rm api /api add-light you@example.com
docker compose up -d
```

If `add-light` says the device is offline although the light works, a Docker network may be using the same addresses as your Wi-Fi. This happens on an iPhone hotspot (`172.20.10.x`). Compare with `docker network ls -q | xargs docker network inspect -f '{{.Name}} {{(index .IPAM.Config 0).Subnet}}'`, or run the API without Docker: `docker compose stop api`, then `go run ./cmd/api` with the same settings.

`/api migrate` applies the migrations built into the program, then exits. The Docker image does this each time it starts. For a deployed API, make the secret with `openssl rand -hex 32`.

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
