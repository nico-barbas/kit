FROM golang:1.26-alpine AS build

ARG TARGETARCH
ARG TAILWIND_VERSION=v4.3.3

# libstdc++ and libgcc are runtime dependencies of the musl Tailwind binary
RUN apk add --no-cache libstdc++ libgcc

# Tailwind v4 standalone CLI (musl variant for Alpine)
RUN case "$TARGETARCH" in \
      amd64) arch=x64 ;; \
      arm64) arch=arm64 ;; \
      *) echo "unsupported arch: $TARGETARCH" && exit 1 ;; \
    esac \
 && wget -qO /usr/local/bin/tailwindcss \
      "https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND_VERSION}/tailwindcss-linux-${arch}-musl" \
 && chmod +x /usr/local/bin/tailwindcss

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go install github.com/a-h/templ/cmd/templ@v0.3.1070

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    templ generate \
 && tailwindcss -i ./static/css/input.css -o ./static/css/output.css --minify \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app .

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/app ./app
COPY --from=build /src/static ./static

USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/app/app"]
