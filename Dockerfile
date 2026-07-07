ARG GO_VERSION=1
FROM golang:${GO_VERSION}-bookworm as builder

WORKDIR /usr/src/app
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN go build -v -o /run-app .


# Build utility programs
WORKDIR /usr/src/app/utils/subscriber_sync
RUN go build -o /subscriber_sync_exe .

WORKDIR /usr/src/app/utils/seed
RUN go build -o /seed_exe .

WORKDIR /usr/src/app/utils/depositer
RUN go build -o /depositer_exe .

FROM debian:bookworm

# Install sqlite3 and root certificates
RUN apt-get update && apt-get install -y curl && apt-get install -y sqlite3 && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*

# Create data directory for persistent storage
RUN mkdir -p /data

# Set working directory
WORKDIR /app

# Install supercronic 
ENV SUPERCRONIC_URL=https://github.com/aptible/supercronic/releases/download/v0.2.43/supercronic-linux-amd64 \
    SUPERCRONIC_SHA1SUM=f97b92132b61a8f827c3faf67106dc0e4467ccf2 \
    SUPERCRONIC=supercronic-linux-amd64

RUN curl -fsSLO "$SUPERCRONIC_URL" \
 && echo "${SUPERCRONIC_SHA1SUM}  ${SUPERCRONIC}" | sha1sum -c - \
 && chmod +x "$SUPERCRONIC" \
 && mv "$SUPERCRONIC" "/usr/local/bin/${SUPERCRONIC}" \
 && ln -s "/usr/local/bin/${SUPERCRONIC}" /usr/local/bin/supercronic

# Copy binaries and required files
COPY --from=builder /run-app /usr/local/bin/
COPY --from=builder /seed_exe /app/seed_exe
COPY --from=builder /subscriber_sync_exe /app/subscriber_sync_exe
COPY --from=builder /depositer_exe /app/depositer_exe

COPY cron/crontab /app/crontab
COPY sqlite/ /app/sqlite/
COPY templates/ /app/templates/
COPY assets/ /app/assets/
COPY docker-entrypoint.sh /app/docker-entrypoint.sh

RUN chmod +x /app/docker-entrypoint.sh /app/seed_exe

ENTRYPOINT ["/app/docker-entrypoint.sh"]
