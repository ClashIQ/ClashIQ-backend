# ==============================================================================
# Stage 1: Build the static Go binary
# ==============================================================================
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Install git and ca-certificates for dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Cache dependencies
COPY backend/go.mod backend/go.sum ./
RUN go mod download

# Copy backend source code
COPY backend/ ./

# Compile statically linked binary with stripped debug symbols (-s -w)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X main.version=1.0.0" \
    -o /app/bin/examarena-api ./cmd/api

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o /app/bin/examarena-migrate ./cmd/migrate

# ==============================================================================
# Stage 2: Minimal, secure production runtime image (~20MB)
# ==============================================================================
FROM alpine:3.20

WORKDIR /app

# Add unprivileged user for security
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

# Install ca-certificates for HTTPS/TLS communication with Supabase and GCP
RUN apk --no-cache add ca-certificates tzdata

# Copy compiled binaries from builder
COPY --from=builder /app/bin/examarena-api /app/examarena-api
COPY --from=builder /app/bin/examarena-migrate /app/examarena-migrate

# Copy database migrations for startup migration checks
COPY database/ /app/database/

# Switch to non-root user
USER appuser

# Cloud Run default port
EXPOSE 8080

ENTRYPOINT ["/app/examarena-api"]

