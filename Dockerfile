# Stage 1: Build binary Go
FROM golang:1.26-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/himaru .

# Stage 2: Runtime Debian slim + LibreOffice Writer
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    libreoffice-writer \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=builder /out/himaru /app/himaru
COPY templates/ /app/templates/
COPY templates_docx/ /app/templates_docx/
COPY static/ /app/static/

ENV PORT=8080
EXPOSE 8080

CMD ["/app/himaru"]
