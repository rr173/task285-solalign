package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"task285-solalign/internal/model"
	"task285-solalign/internal/service"
	"task285-solalign/internal/store"
)

func newProbeServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/probe-http.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(service.New(db)).Handler()
}

func TestSealedRunIngestMapsUnprocessable(t *testing.T) {
	h := newProbeServer(t)
	body := strings.NewReader(`{"name":"probe-run","mission":"m","window_secs":30}`)
	req := httptest.NewRequest(http.MethodPost, "/api/runs", body)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create run=%d body=%s", rec.Code, rec.Body.String())
	}
	var run model.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	body = strings.NewReader(`{"name":"temp","kind":"temperature"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/runs/"+run.ID+"/payloads", body)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create payload=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload model.Payload
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/runs/"+run.ID+"/seal", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("seal=%d body=%s", rec.Code, rec.Body.String())
	}
	frameBody := fmt.Sprintf(`{"frames":[{"payload_id":"%s","seq":1,"boot_id":0,"local_time":"2026-08-10T00:00:00Z","metric":"temp","value":1}]}`, payload.ID)
	req = httptest.NewRequest(http.MethodPost, "/api/runs/"+run.ID+"/frames", strings.NewReader(frameBody))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sealed ingest status=%d body=%s", rec.Code, rec.Body.String())
	}
}
