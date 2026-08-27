FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /discovery-engine ./cmd/discovery

FROM alpine:3.20
# Alpine (not scratch) because the Docker client needs DNS resolution
# and ca-certificates for potential HTTPS connections
RUN apk add --no-cache ca-certificates
COPY --from=builder /discovery-engine /discovery-engine
COPY migrations/ /migrations/
ENV API_PORT=8090
EXPOSE 8090
ENTRYPOINT ["/discovery-engine"]
