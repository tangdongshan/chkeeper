# Multi-stage build for CHKeeper
# Stage 1: Build frontend
FROM node:20-alpine AS frontend
WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build backend with embedded frontend
FROM golang:1.21-alpine AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /app/web/dist ./web/dist
RUN go build -o chkeeper-server ./cmd/server/

# Stage 3: Runtime
FROM alpine:3.18
RUN apk add --no-cache ca-certificates curl
WORKDIR /app
COPY --from=backend /app/chkeeper-server .
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD curl -f http://localhost:8080/health || exit 1
CMD ["./chkeeper-server"]
