# syntax=docker/dockerfile:1

# ---------- tahap build ----------
FROM golang:1.24-alpine AS builder

WORKDIR /src

# Dependensi disalin lebih dulu supaya layer-nya dipakai ulang selama go.mod tidak berubah.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO dimatikan supaya hasilnya binary statis yang bisa jalan di image scratch/alpine.
# Flag -s -w membuang tabel simbol dan debug info (binary ~30% lebih kecil).
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/medikita-api ./cmd/api

# ---------- tahap runtime ----------
FROM alpine:3.21

# ca-certificates untuk koneksi TLS, tzdata supaya Asia/Jakarta dikenali,
# curl untuk HEALTHCHECK.
RUN apk add --no-cache ca-certificates tzdata curl && \
    adduser -D -u 10001 medikita

WORKDIR /app
COPY --from=builder /out/medikita-api /app/medikita-api

# Jalan sebagai user biasa: kalau ada celah di aplikasi, penyerang tidak langsung jadi root.
USER medikita

ENV APP_ENV=dev \
    HTTP_PORT=8080 \
    TZ=Asia/Jakarta

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
    CMD curl -fsS http://localhost:8080/healthz || exit 1

ENTRYPOINT ["/app/medikita-api"]
