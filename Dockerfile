# -------------------------------------------------------------------
# Stage 1: Build frontend (Vite)
# -------------------------------------------------------------------
FROM node:20-alpine AS ui-builder
WORKDIR /app/ui
COPY ui/package.json ./
RUN npm install
COPY ui/ .
RUN npm run build

# -------------------------------------------------------------------
# Stage 2: Compile Go binary (CGO_ENABLED=0, static)
# -------------------------------------------------------------------
FROM golang:1.27-alpine AS go-builder
WORKDIR /app
COPY . .
COPY --from=ui-builder /app/ui/dist ./ui/dist
RUN CGO_ENABLED=0 go build -o /app/doodlebook ./apps/server/cmd/doodlebook

# -------------------------------------------------------------------
# Stage 3: Runtime (alpine)
# -------------------------------------------------------------------
FROM alpine:3.20
WORKDIR /app
RUN apk --no-cache add ca-certificates
COPY --from=go-builder /app/doodlebook /app/doodlebook
COPY --from=ui-builder /app/ui/dist /app/ui/dist

VOLUME /app/pb_data
EXPOSE 8090 8022

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://127.0.0.1:8090/ || exit 1

ENTRYPOINT ["/app/doodlebook", "serve", "--dir", "/app/pb_data", "--http", "0.0.0.0:8090", "--ssh", "0.0.0.0:8022"]
