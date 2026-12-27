FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /api ./cmd/api

# tzdata holds the time zones. Not root.
FROM alpine:3.24
RUN apk add --no-cache tzdata
COPY --from=build /api /api
USER nobody
EXPOSE 8080
# Update the database, then start. If the update fails, the API does not start
# and the host keeps the old version. "exec" lets the API receive the host's
# stop signal directly, so it can finish its work first.
CMD ["/bin/sh", "-c", "/api migrate && exec /api"]
