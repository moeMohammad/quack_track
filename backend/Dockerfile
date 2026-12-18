FROM golang:1.27-alpine AS build

ARG TARGETARCH

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o quacktrack ./cmd/quacktrack

FROM gcr.io/distroless/static-debian13:nonroot

WORKDIR /app

COPY --from=build /app/quacktrack /app/quacktrack

EXPOSE 8080

ENTRYPOINT ["/app/quacktrack"]
