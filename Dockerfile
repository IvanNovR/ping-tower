FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o /out/checker ./cmd/checker
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o /out/alerter ./cmd/alerter
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o /out/telegram-bot ./cmd/telegram-bot

FROM gcr.io/distroless/static-debian12

WORKDIR /
COPY --from=builder /out/api /api
COPY --from=builder /out/checker /checker
COPY --from=builder /out/alerter /alerter
COPY --from=builder /out/telegram-bot /telegram-bot

EXPOSE 8080
ENTRYPOINT ["/api"]

