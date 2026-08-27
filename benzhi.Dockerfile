# 评测构建用（与 Dockerfile 同源，供 build_benzhi_docker.sh 引用）
FROM golang:1.26.3-bookworm

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /solalign ./cmd/solalign

EXPOSE 8080
ENTRYPOINT ["/solalign"]
CMD ["--smoke-test"]
