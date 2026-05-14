FROM golang:1.25-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/logsparser ./cmd/app

FROM alpine:3.22

WORKDIR /app

COPY --from=builder /bin/logsparser /app/logsparser
COPY migrations /app/migrations

ENV PORT=8080
ENV DATA_DIR=/app/data
ENV MIGRATIONS_DIR=/app/migrations

EXPOSE 8080

CMD ["/app/logsparser"]
