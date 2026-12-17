FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /mpd-service .

FROM alpine:latest
RUN apk add --no-cache docker-cli
COPY --from=builder /mpd-service /mpd-service
WORKDIR /app
EXPOSE 8080
ENTRYPOINT ["/mpd-service"]
