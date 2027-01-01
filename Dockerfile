FROM golang:1.26.12-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/server ./cmd/importer ./cmd/search

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/ /usr/local/bin/
# A rebuild needs far more temporary space than memory-backed /tmp may have.
ENV SQLITE_TMPDIR=/data/tmp TMPDIR=/data/tmp
USER 1000:1000
EXPOSE 8090
CMD ["server", "-db", "/data/shows.db", "-addr", "0.0.0.0:8090"]
