package httpapi

import (
	"net/http"

	"task285-solalign/internal/model"
	"task285-solalign/internal/service"
)

// createRunRequest 创建运行请求体。
type createRunRequest struct {
	Name       string  `json:"name"`
	Mission    string  `json:"mission"`
	WindowSecs float64 `json:"window_secs"`
}

// createRun POST /api/runs
func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, model.NewAPIError("bad_request", "invalid request body", err))
		return
	}
	run, err := s.app.CreateRun(r.Context(), req.Name, req.Mission, req.WindowSecs)
	if err != nil {
		writeErr(w, err)
		return
	}
	created(w, run)
}

// listRuns GET /api/runs
func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.app.Runs.List(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, runs)
}

// getRun GET /api/runs/{runID}
func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.app.Runs.Get(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, run)
}

// sealRun POST /api/runs/{runID}/seal
func (s *Server) sealRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.app.SealRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, run)
}

// advanceRun POST /api/runs/{runID}/advance
func (s *Server) advanceRun(w http.ResponseWriter, r *http.Request) {
	flow := service.NewRunFlow(s.app)
	desc, err := flow.Advance(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, map[string]string{"transition": desc})
}

// runStats GET /api/runs/{runID}/stats
func (s *Server) runStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.app.Runs.Stat(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, st)
}

// createPayloadRequest 创建载荷请求体。
type createPayloadRequest struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// createPayload POST /api/runs/{runID}/payloads
func (s *Server) createPayload(w http.ResponseWriter, r *http.Request) {
	var req createPayloadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, model.NewAPIError("bad_request", "invalid request body", err))
		return
	}
	p, err := s.app.RegisterPayload(r.Context(), pathParam(r, "runID"), req.Name, req.Kind)
	if err != nil {
		writeErr(w, err)
		return
	}
	created(w, p)
}

// listPayloads GET /api/runs/{runID}/payloads
func (s *Server) listPayloads(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Payloads.ListByRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}
