ARG TOOLS_IMAGE=goconv-tools:latest

FROM golang:1.26-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-arm64} \
    go build -trimpath -ldflags="-s -w" -o /out/goconv ./cmd/server/

FROM ${TOOLS_IMAGE} AS runtime

COPY --from=builder /out/goconv /app/goconv
COPY ./config /app/config
RUN mkdir -p /app/storage/outputs /app/storage/logs /app/tmp
WORKDIR /app
EXPOSE 8000

HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD token="${GOCONV_TOKEN:-}"; \
      if [ -z "$token" ]; then \
        wget -qO- http://127.0.0.1:8000/v1/healthz >/dev/null || exit 1; \
      else \
        wget -qO- --header="X-Internal-Token: $token" http://127.0.0.1:8000/v1/readyz >/dev/null || exit 1; \
      fi

ENTRYPOINT ["/app/goconv", "-conf", "/app/config/prod.yml"]
