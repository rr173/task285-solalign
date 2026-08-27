# BENZHI 评测说明

基于 Go 实现的行星车科学载荷时标对齐 Web 项目，一款后端服务，完成载荷本地时钟到 UTC 与火星日时标的换算、跨载荷同窗关联与不可变对齐快照发布。

## 启动

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go run ./cmd/solalign --addr :8080 --db solalign.db
```

## 自检（不启动长驻服务）

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go run ./cmd/solalign --smoke-test
```

## 构建门禁

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test ./...
```

## HTTP API

路由统一 `/api` 前缀：运行创建/封存/推进、载荷注册、帧写入/换算/重算、时钟包注册/隔离、日界标记、跨载荷关联/复核、快照草稿/发布/查询、统计与健康检查。

## 持久化

SQLite（modernc.org/sqlite 纯 Go 驱动），保存运行、载荷、帧、时钟包、日界、关联事件、快照与隔离记录；重启后从未完成换算处恢复，帧序号幂等，封存快照固定校时包。
