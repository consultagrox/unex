# Imagen de produccion de Avalancha (Render, Fly.io o cualquier host Docker).
# Compila un binario estatico (sin CGO: el driver SQLite es Go puro) y lo
# ejecuta como usuario sin privilegios. Escucha en $PORT (Render lo define).

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/avalancha ./cmd/avalancha

FROM alpine:3.22
RUN adduser -D -H -u 10001 app && mkdir -p /data && chown app /data
COPY --from=build /out/avalancha /usr/local/bin/avalancha
USER app
ENV PORT=8080
EXPOSE 8080
# La base vive en /data. En Render gratis el disco es efimero: se reinicia
# al dormir o redesplegar. Con un volumen montado en /data persiste.
CMD ["avalancha", "-db", "/data/avalancha.db", "-secure-cookie"]
