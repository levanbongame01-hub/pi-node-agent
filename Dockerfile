FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY go.sum* ./
COPY cmd ./cmd
COPY internal ./internal
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pi-node-agent ./cmd/agent

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=build /out/pi-node-agent /pi-node-agent
EXPOSE 8080 4001
ENV PORT=8080
ENTRYPOINT ["/pi-node-agent"]
