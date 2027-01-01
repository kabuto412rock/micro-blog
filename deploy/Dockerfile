# 在專案根目錄建置：docker build -f deploy/Dockerfile .

FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend ./
# 前端和公開文章頁共用 prose.css
COPY internal/static/css /src/internal/static/css
RUN npm run build

# 版本需和 go.mod 的 toolchain 一致，更新時兩邊一起改
FROM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/micro-blog ./cmd/micro-blog

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
# 寄信時需要用憑證確認郵件伺服器的身分
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
WORKDIR /app
COPY --from=backend /out/micro-blog ./
COPY config.yaml ./
COPY internal/template ./internal/template
COPY internal/static ./internal/static
COPY --from=frontend /src/frontend/dist ./frontend/dist
ENV GIN_MODE=release SERVER_HOST=0.0.0.0 SERVER_PORT=8080
USER nobody
EXPOSE 8080
ENTRYPOINT ["./micro-blog"]
