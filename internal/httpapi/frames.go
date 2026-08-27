package httpapi

import (
	"net/http"
	"time"

	"task285-solalign/internal/model"
)

// ingestFramesRequest 批量接收帧。
type ingestFramesRequest struct {
	Frames []frameInput `json:"frames"`
}

// frameInput 单帧输入。
type frameInput struct {
	PayloadID string    `json:"payload_id"`
	Seq       int64     `json:"seq"`
	BootID    int64     `json:"boot_id"`
	LocalTime time.Time `json:"local_time"`
	Metric    string    `json:"metric"`
	Value     float64   `json:"value"`
}

// ingestFrames POST /api/runs/{runID}/frames
func (s *Server) ingestFrames(w http.ResponseWriter, r *http.Request) {
	runID := pathParam(r, "runID")
	var req ingestFramesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, model.NewAPIError("bad_request", "invalid request body", err))
		return
	}
	if len(req.Frames) == 0 {
		writeErr(w, model.NewAPIError("bad_request", "frames must not be empty", nil))
		return
	}
	results := make([]any, 0, len(req.Frames))
	for _, in := range req.Frames {
		f := &model.Frame{
			RunID:     runID,
			PayloadID: in.PayloadID,
			Seq:       in.Seq,
			BootID:    in.BootID,
			LocalTime: in.LocalTime,
			Metric:    in.Metric,
			Value:     in.Value,
		}
		res, err := s.app.Ingest.Ingest(r.Context(), f)
		if err != nil {
			writeErr(w, err)
			return
		}
		results = append(results, res)
	}
	ok(w, map[string]any{"ingested": results})
}

// listFrames GET /api/runs/{runID}/frames
func (s *Server) listFrames(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Frames.ListByRun(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}

// getFrame GET /api/runs/{runID}/frames/{frameID}
func (s *Server) getFrame(w http.ResponseWriter, r *http.Request) {
	f, err := s.app.Frames.Get(r.Context(), pathParam(r, "frameID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if f.RunID != pathParam(r, "runID") {
		writeErr(w, model.ErrPayloadMismatch)
		return
	}
	ok(w, f)
}

// reconvertFrame POST /api/runs/{runID}/frames/{frameID}/reconvert
func (s *Server) reconvertFrame(w http.ResponseWriter, r *http.Request) {
	res, err := s.app.Calibrator.Reconvert(r.Context(), pathParam(r, "runID"), pathParam(r, "frameID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, res)
}
