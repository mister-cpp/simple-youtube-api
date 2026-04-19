FROM golang:1.25.4-alpine AS builder

RUN apk add --no-cache git

WORKDIR /app

COPY . .

RUN go mod download
RUN go build -o main ./cmd/api/main.go

FROM alpine:3.21

WORKDIR /app

RUN apk add --no-cache ca-certificates curl tini ffmpeg

COPY --from=builder /app/main /app/main

RUN mkdir -p temp_downloads

EXPOSE 8082

ENTRYPOINT ["tini", "--"]
CMD ["./main"]
