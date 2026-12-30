FROM golang:1.25.5-trixie AS backend
WORKDIR /src
RUN apt-get update && apt-get install -y --no-install-recommends xz-utils
RUN --mount=type=secret,id=ca,target=/etc/ssl/certs/ca-certificates.crt curl -fsSL https://github.com/ip7z/7zip/releases/download/26.07/7z2607-linux-x64.tar.xz -o z.tar.xz && echo '727abe35ce156da6eb45c369467e2d10ca22939b647fe5c011745d9556a55615  z.tar.xz' | sha256sum -c - && tar xf z.tar.xz 7zzs && chmod 755 7zzs
RUN --mount=type=secret,id=ca,target=/etc/ssl/certs/ca-certificates.crt curl -fsSL https://github.com/ip7z/7zip/releases/download/26.07/7z2607-src.tar.xz -o source.tar.xz && echo 'f1ed25ecc098873afa6de38ebc19c796920f43b28521cd93019a4141da9bebe7  source.tar.xz' | sha256sum -c -
COPY go.* ./
RUN --mount=type=secret,id=ca,target=/etc/ssl/certs/ca-certificates.crt go mod download
COPY *.go ./
RUN --mount=type=cache,target=/root/.cache/go-build go build -trimpath -o /app .
FROM node:22.22.0-trixie-slim AS frontend
WORKDIR /src
COPY package*.json ./
RUN --mount=type=secret,id=ca NODE_EXTRA_CA_CERTS=/run/secrets/ca npm ci --no-audit
COPY index.html tsconfig.json vite.config.ts ./
COPY web web
RUN npm run build
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
WORKDIR /app
COPY --from=backend /src/7zzs /usr/local/bin/7zz
COPY --from=backend /src/source.tar.xz /app/notices/7zip-source.tar.xz
COPY notices notices
COPY --from=backend /app /app/extractarr
COPY --from=frontend /src/dist dist
USER 568:568
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s CMD ["/app/extractarr","health"]
ENTRYPOINT ["/app/extractarr"]
