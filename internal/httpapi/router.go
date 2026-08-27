package httpapi

import (
	"log"
	"net/http"
	"time"

	"task285-solalign/internal/service"
)

// Server 封装 HTTP 处理器。
type Server struct {
	app *service.App
}

// New 构造 Server 并注册全部路由。
func New(app *service.App) *Server {
	return &Server{app: app}
}

// Handler 返回根路由（含中间件与全部 /api 路由）。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	return s.logging(mux)
}

// routes 注册全部 API 路由。
func (s *Server) routes(mux *http.ServeMux) {
	// 运行
	mux.HandleFunc("POST /api/runs", s.createRun)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("GET /api/runs/{runID}", s.getRun)
	mux.HandleFunc("POST /api/runs/{runID}/seal", s.sealRun)
	mux.HandleFunc("POST /api/runs/{runID}/advance", s.advanceRun)
	mux.HandleFunc("GET /api/runs/{runID}/stats", s.runStats)

	// 载荷
	mux.HandleFunc("POST /api/runs/{runID}/payloads", s.createPayload)
	mux.HandleFunc("GET /api/runs/{runID}/payloads", s.listPayloads)

	// 帧
	mux.HandleFunc("POST /api/runs/{runID}/frames", s.ingestFrames)
	mux.HandleFunc("GET /api/runs/{runID}/frames", s.listFrames)
	mux.HandleFunc("GET /api/runs/{runID}/frames/{frameID}", s.getFrame)
	mux.HandleFunc("POST /api/runs/{runID}/frames/{frameID}/reconvert", s.reconvertFrame)

	// 时钟包
	mux.HandleFunc("POST /api/runs/{runID}/clocks", s.registerClock)
	mux.HandleFunc("GET /api/runs/{runID}/clocks", s.listClocks)
	mux.HandleFunc("POST /api/runs/{runID}/clocks/{clockID}/quarantine", s.quarantineClock)
	mux.HandleFunc("GET /api/runs/{runID}/quarantines", s.listQuarantines)

	// 日界
	mux.HandleFunc("POST /api/runs/{runID}/datelines", s.addDateline)
	mux.HandleFunc("GET /api/runs/{runID}/datelines", s.listDatelines)

	// 校时与关联
	mux.HandleFunc("POST /api/runs/{runID}/convert", s.convertAll)
	mux.HandleFunc("POST /api/runs/{runID}/associate", s.associate)
	mux.HandleFunc("GET /api/runs/{runID}/events", s.listEvents)
	mux.HandleFunc("POST /api/events/{eventID}/review", s.reviewEvent)

	// 快照
	mux.HandleFunc("POST /api/runs/{runID}/snapshots/draft", s.createSnapshotDraft)
	mux.HandleFunc("POST /api/snapshots/{snapshotID}/publish", s.publishSnapshot)
	mux.HandleFunc("GET /api/runs/{runID}/snapshots", s.listSnapshots)
	mux.HandleFunc("GET /api/snapshots/{snapshotID}", s.getSnapshot)

	// 健康检查
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		ok(w, map[string]string{"status": "ok"})
	})
}

// logging 记录请求耗时。
func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start))
	})
}
