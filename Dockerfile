# Build stage
FROM golang:1.25-alpine AS build

WORKDIR /src

# Dependencies first so the module cache survives source-only changes.
COPY shiraz-transport-api/go.mod shiraz-transport-api/go.sum ./
RUN go mod download

COPY shiraz-transport-api/ ./

# CGO off produces a static binary; the JSON datasets are compiled in via go:embed,
# so the final image needs nothing from the source tree.
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/shiraz-transport-api ./cmd/main.go

# Runtime stage
FROM alpine:3.20

# ca-certificates for outbound HTTPS to Nominatim and Overpass.
# tzdata so time.LoadLocation("Asia/Tehran") resolves instead of falling back.
RUN apk add --no-cache ca-certificates tzdata

COPY --from=build /out/shiraz-transport-api /usr/local/bin/shiraz-transport-api

# Most free platforms inject PORT; this is the fallback for a plain `docker run`.
ENV PORT=8080
EXPOSE 8080

USER nobody

ENTRYPOINT ["/usr/local/bin/shiraz-transport-api"]
