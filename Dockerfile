# --- build stage ---
FROM golang:1.23-alpine AS build
WORKDIR /src

# Cache module downloads in their own layer
COPY go.mod go.sum ./
RUN go mod download

# Build the static binary
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# --- runtime stage ---
# distroless/static = no shell, no package manager, tiny image. Safe for pure-Go binaries.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app

COPY --from=build /out/server      /app/server
COPY --from=build /src/templates   /app/templates
COPY --from=build /src/static      /app/static

EXPOSE 8083
USER nonroot:nonroot
ENTRYPOINT ["/app/server"]
