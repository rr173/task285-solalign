// Package httpapi 提供 HTTP 接口层，路由统一以 /api 开头。
package httpapi

import (
	"encoding/json"
	"log"
	"net/http"

	"task285-solalign/internal/model"
)

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response: %v", err)
	}
}

// errorBody 是统一错误响应结构。
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeErr 依据领域错误映射状态码并输出。
func writeErr(w http.ResponseWriter, err error) {
	writeJSON(w, model.HTTPStatusOf(err), errorBody{
		Code:    model.CodeOf(err),
		Message: err.Error(),
	})
}

// decodeJSON 解析请求体并做基本大小限制。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

// pathParam 从路径参数表读取值。
func pathParam(r *http.Request, key string) string {
	v := r.PathValue(key)
	return v
}

// ok 输出 200。
func ok(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

// created 输出 201。
func created(w http.ResponseWriter, v any) { writeJSON(w, http.StatusCreated, v) }
