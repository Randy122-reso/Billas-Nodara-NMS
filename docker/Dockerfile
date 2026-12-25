# Billas Go v1.0 — image produksi scratch (keputusan Bab 7: scratch produksi,
# Alpine hanya varian debug, UPX dilarang).
# Build: docker build -f docker/Dockerfile -t billas-go:local .

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/billas ./cmd/billas

FROM scratch
LABEL org.opencontainers.image.title="billas-go"
LABEL org.opencontainers.image.description="Billing + BurstCalc + ZeroTier test + Monitoring Nodara-NMS dalam 1 binary"
COPY --from=build /out/billas /billas
ENV APP_LISTEN_PORT=8080 DB_PATH=/data/billas.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/billas"]
CMD ["serve"]
# healthcheck dipanggil lewat compose: /billas healthcheck (GET /health lokal).
