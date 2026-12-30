FROM node:24.13.0-alpine AS frontend-dev
RUN npm install --global pnpm@11.25.0
WORKDIR /workspace/frontend

FROM frontend-dev AS frontend-build
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN test -s public/desktop-builds/manifest.json \
    && test -s public/desktop-builds/Serpentmaster-macos-universal.zip \
    && test -s public/desktop-builds/Serpentmaster.exe \
    && test -s public/desktop-builds/Serpentmaster-linux-amd64.zip
RUN pnpm build

FROM golang:1.25.11-alpine AS backend-dev
WORKDIR /workspace
RUN mkdir /app

FROM backend-dev AS backend-build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend-build /workspace/frontend/dist ./cmd/server/dist
RUN CGO_ENABLED=0 go build -trimpath -tags production -o /app/serpentmaster ./cmd/server

FROM scratch AS production
COPY --from=backend-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=backend-build /app/serpentmaster /app/serpentmaster
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/serpentmaster"]
