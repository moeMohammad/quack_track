FROM golang:1.26-alpine AS build

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o quacktrack ./cmd/quacktrack

FROM alpine:3.22

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=build /app/quacktrack /app/quacktrack

ENV SERVER_PORT=8080
EXPOSE 8080

ENTRYPOINT ["/app/quacktrack"]
