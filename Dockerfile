FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Do NOT use ./... — hub.go / hub/hub.go name collision fails with Go 1.22+
RUN go build -o /docker-session .

# docker:cli gives us the Docker CLI binary so the hub can shell out to it.
# No daemon is included — it connects to the host daemon via the mounted socket.
FROM docker:27-cli

WORKDIR /app
COPY --from=builder /docker-session /usr/local/bin/docker-session

EXPOSE 4444

ENTRYPOINT ["docker-session"]
CMD ["-listen", ":4444", "-config", "/app/browsers.json"]
