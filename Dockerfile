# Vaidyantra image: static web export + Go API. Build online (not on the LOQ).
FROM node:24-slim AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27 AS api
WORKDIR /api
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ ./
RUN CGO_ENABLED=0 go build -o /front-desk . && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /front-desk /front-desk
COPY --from=web /web/out /web
COPY --from=api --chown=65532:65532 /data /data
ENV FRONT_DESK_WEB_DIR=/web FRONT_DESK_DATA_DIR=/data
ENTRYPOINT ["/front-desk"]
