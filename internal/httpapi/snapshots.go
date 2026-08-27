package httpapi

import (
	"net/http"
)

// createSnapshotDraft POST /api/runs/{runID}/snapshots/draft
func (s *Server) createSnapshotDraft(w http.ResponseWriter, r *http.Request) {
	snap, err := s.app.Snapshot.CreateDraft(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	created(w, snap)
}

// publishSnapshot POST /api/snapshots/{snapshotID}/publish
// 需要 runID：先查快照归属运行。
func (s *Server) publishSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshotID := pathParam(r, "snapshotID")
	snap, err := s.app.Snapshot.Get(r.Context(), snapshotID)
	if err != nil {
		writeErr(w, err)
		return
	}
	pub, err := s.app.Snapshot.Publish(r.Context(), snap.RunID, snapshotID)
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, pub)
}

// listSnapshots GET /api/runs/{runID}/snapshots
func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Snapshot.List(r.Context(), pathParam(r, "runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, list)
}

// getSnapshot GET /api/snapshots/{snapshotID}
func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.app.Snapshot.Get(r.Context(), pathParam(r, "snapshotID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ok(w, snap)
}
