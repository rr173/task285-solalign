# task285-solalign 行星车科学载荷时标对齐服务

## 业务

行星科学家需要确认一个温度峰与光谱观测是否真发生在同一火星日窗口。本服务导入载荷帧、时钟包与日界标记，把载荷本地时钟换算为统一 UTC 与火星日（sol）时标，处理载荷重启偏移，建立跨载荷同窗关联；研究者可隔离失效时钟包、复核错配事件、锁定对齐版本并发布不可变快照。

## 核心概念

- **观测运行**：接收中 → 待校时 → 待关联 → 已发布 → 封存。
- **观测帧**：原始 → 已换算 / 时标冲突 → 排除。
- **时钟包**：载荷本地时钟与 UTC 的校准关系（offset = utc − local），每次重启产生新 boot。
- **日界标记**：UTC 锚点 ↔ sol 编号，换算火星日时标的基准。
- **关联事件**：候选 → 同窗 / 错配 → 确认 / 否决。
- **对齐快照**：草稿 → 发布（不可变）→ 替代。

## 标准命令

```bash
# 构建 / 静态检查 / 测试
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...

# 自检（不启动长驻服务）
CGO_ENABLED=0 GOTOOLCHAIN=local go run ./cmd/solalign --smoke-test

# 启动服务
CGO_ENABLED=0 GOTOOLCHAIN=local go run ./cmd/solalign --addr :8080 --db solalign.db
```

## API 入口（前缀 /api）

| 能力 | 入口 |
|---|---|
| 创建/列出/查询/封存运行 | POST /api/runs；GET /api/runs；GET /api/runs/{id}；POST /api/runs/{id}/seal |
| 运行推进/统计 | POST /api/runs/{id}/advance；GET /api/runs/{id}/stats |
| 载荷注册/列表 | POST /api/runs/{id}/payloads；GET /api/runs/{id}/payloads |
| 帧写入/列表/详情/重算 | POST /api/runs/{id}/frames；GET /api/runs/{id}/frames；GET /api/runs/{id}/frames/{fid}；POST /api/runs/{id}/frames/{fid}/reconvert |
| 时钟包注册/列表/隔离 | POST /api/runs/{id}/clocks；GET /api/runs/{id}/clocks；POST /api/runs/{id}/clocks/{cid}/quarantine |
| 隔离列表 | GET /api/runs/{id}/quarantines |
| 日界添加/列表 | POST /api/runs/{id}/datelines；GET /api/runs/{id}/datelines |
| 校时换算/跨载荷关联 | POST /api/runs/{id}/convert；POST /api/runs/{id}/associate |
| 关联事件列表/复核 | GET /api/runs/{id}/events；POST /api/events/{eid}/review |
| 快照草稿/发布/列表/详情 | POST /api/runs/{id}/snapshots/draft；POST /api/snapshots/{sid}/publish；GET /api/runs/{id}/snapshots；GET /api/snapshots/{sid} |
| 健康检查 | GET /api/health |

## 持久化

SQLite（modernc.org/sqlite 纯 Go 驱动，CGO 无关），建表迁移由 store 包在打开时执行；帧按 (run, payload, seq) 幂等，重启后恢复未完成换算，封存快照固定校时包，已发布快照不可变。
