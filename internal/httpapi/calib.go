package httpapi

import (
	"net/http"

	"task285-solalign/internal/model"
)

// convertAll POST /api/runs/{runID}/convert
func (s *Server) convertAll(w http.ResponseWriter, r *http.Request) {
	results, err := s.app.Calibrator.ConvertAll(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, map[string]any{"converted": results})
}

// associate POST /api/runs/{runID}/associate
func (s *Server) associate(w http.ResponseWriter, r *http.Request) {
	res, err := s.app.Aligner.Associate(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, res)
}

// listEvents GET /api/runs/{runID}/events
func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Events.ListByRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}

// reviewEventRequest 复核请求体。
type reviewEventRequest struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}

// reviewEvent POST /api/events/{eventID}/review
func (s *Server) reviewEvent(w http.ResponseWriter, r *http.Request) {
	var req reviewEventRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, model.NewAPIError("bad_request", "invalid request body", err))
		return
	}
	ev, err := s.app.Aligner.Review(r.Context(), pathParam(r, "eventID"), req.Approve, req.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, ev)
}
