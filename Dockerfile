FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pi-node-agent ./cmd/agent

FROM scratch
COPY --from=build /out/pi-node-agent /pi-node-agent
EXPOSE 8080
ENV PORT=8080
ENTRYPOINT ["/pi-node-agent"]
