### Build the www web assets
###
# Docker Hub mirror: Hub and public.ecr.aws both rate-limit anonymous pulls,
# which failed CI and every Dependabot check of these images.
FROM mirror.gcr.io/library/node:26-alpine AS web-builder-www
WORKDIR /app
# Install NodeJS dependencies for www and the design system it links to (npm workspaces)
COPY ./package.json ./package-lock.json ./
COPY ./www/package.json ./www/
COPY ./design/core/package.json ./design/core/
COPY ./design/docs/package.json ./design/docs/
RUN npm ci --no-audit --no-fund -w www
COPY ./design/core ./design/core
COPY ./www ./www
RUN npm run build -w www

### Build the main bot
###
FROM mirror.gcr.io/library/golang:1.27-alpine AS builder
WORKDIR /app
# Disable CGO
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
COPY --from=web-builder-www /app/www/build /app/www/build
RUN go build -ldflags "-s -w" -o /app/rwbyadv3 /app/cmd/bot/main.go && \
    go build -ldflags "-s -w" -o /app/presence /app/cmd/presence/main.go
# Install CA certificates for scratch image
RUN apk --no-cache add ca-certificates && update-ca-certificates

### Final image
###
FROM scratch
COPY --from=builder /app/rwbyadv3 .
COPY --from=builder /app/presence .
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY cards /cards
USER 1000
ENTRYPOINT ["/rwbyadv3"]