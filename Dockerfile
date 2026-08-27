# 单阶段构建：行星车科学载荷时标对齐服务
FROM golang:1.26.3-bookworm

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /solalign ./cmd/solalign

EXPOSE 8080
ENTRYPOINT ["/solalign"]
CMD ["--smoke-test"]
