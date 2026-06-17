# ── Stage 1: Build ─────────────────────────────────────────────────────────────
FROM golang:1.21-alpine AS builder

# gcc is required by go-sqlite3 (CGo)
RUN apk add --no-cache gcc musl-dev

WORKDIR /app

# Copy dependency files first (better Docker layer caching)
COPY go.mod ./

# Copy vendor directory (pre-downloaded dependencies, no network needed)
COPY vendor/ vendor/

# Copy source code
COPY . .

# Build the binary using vendored dependencies
# GONOSUMDB=* skips checksum verification (safe with vendored deps)
RUN CGO_ENABLED=1 GOOS=linux GONOSUMDB='*' GOFLAGS="-mod=vendor" \
    go build -o /app/go-auth-system ./cmd/main.go

# ── Stage 2: Runtime ───────────────────────────────────────────────────────────
FROM alpine:3.19

# sqlite3 shared lib needed at runtime
RUN apk add --no-cache sqlite-libs

WORKDIR /app

# Create the data directory for the SQLite database
RUN mkdir -p /data

# Copy only the compiled binary
COPY --from=builder /app/go-auth-system .

# Data volume for persistent SQLite storage
VOLUME ["/data"]

# DB_PATH can be overridden via environment variable
ENV DB_PATH=/data/auth.db

# Run the CLI app
CMD ["./go-auth-system"]
