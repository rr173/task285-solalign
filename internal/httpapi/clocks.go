package httpapi

import (
	"net/http"
	"time"

	"task285-solalign/internal/model"
)

// registerClockRequest 注册时钟包。
type registerClockRequest struct {
	PayloadID string    `json:"payload_id"`
	BootID    int64     `json:"boot_id"`
	LocalTime time.Time `json:"local_time"`
	UTCTime   time.Time `json:"utc_time"`
}

// registerClock POST /api/runs/{runID}/clocks
func (s *Server) registerClock(w http.ResponseWriter, r *http.Request) {
	runID := pathParam(r, "runID")
	var req registerClockRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, model.NewAPIError("bad_request", "invalid request body", err))
		return
	}
	pkt := &model.ClockPacket{
		RunID:     runID,
		PayloadID: req.PayloadID,
		BootID:    req.BootID,
		LocalTime: req.LocalTime,
		UTCTime:   req.UTCTime,
	}
	res, err := s.app.ClockSvc.Register(r.Context(), pkt)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.app.ClockSvc.DetectOffsetLoop(r.Context(), runID, req.PayloadID); err != nil {
		writeErr(w, err)
		return
	}
	created(w, res)
}

// listClocks GET /api/runs/{runID}/clocks
func (s *Server) listClocks(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Clocks.ListByRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}

// quarantineClock POST /api/runs/{runID}/clocks/{clockID}/quarantine
func (s *Server) quarantineClock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSON(w, r, &req)
	res, err := s.app.Quarantine.QuarantineClock(r.Context(),
		pathParam(r, "runID"), pathParam(r, "clockID"), req.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	created(w, res)
}

// listQuarantines GET /api/runs/{runID}/quarantines
func (s *Server) listQuarantines(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Quarantines.ListByRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}

// addDatelineRequest 添加日界标记。
type addDatelineRequest struct {
	AnchorUTC time.Time `json:"anchor_utc"`
	SolNumber int64     `json:"sol_number"`
}

// addDateline POST /api/runs/{runID}/datelines
func (s *Server) addDateline(w http.ResponseWriter, r *http.Request) {
	var req addDatelineRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, model.NewAPIError("bad_request", "invalid request body", err))
		return
	}
	d, err := s.app.AddDateline(r.Context(), pathParam(r, "runID"), req.AnchorUTC, req.SolNumber)
	if err != nil {
		writeErr(w, err)
		return
	}
	created(w, d)
}

// listDatelines GET /api/runs/{runID}/datelines
func (s *Server) listDatelines(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Datelines.ListByRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}
