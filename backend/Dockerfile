FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /api ./cmd/api

# Alpine rather than an empty image, because the host may run the migrate
# command through a shell. tzdata holds the time zones. Not root.
FROM alpine:3.24
RUN apk add --no-cache tzdata
COPY --from=build /api /api
USER nobody
EXPOSE 8080
# CMD, not ENTRYPOINT, so the host can run "/api migrate" in its place.
CMD ["/api"]
