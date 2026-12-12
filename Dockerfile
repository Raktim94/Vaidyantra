# Synthetic demo image: static web export + Go API. Build online (not on the LOQ).
FROM node:24-slim AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26 AS api
WORKDIR /api
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ ./
RUN CGO_ENABLED=0 go build -o /front-desk .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /front-desk /front-desk
COPY --from=web /web/out /web
ENV FRONT_DESK_WEB_DIR=/web
ENTRYPOINT ["/front-desk"]
