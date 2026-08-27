package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// nullTime 把 time.Time 序列化为库内字符串；零值输出空串（读取时视为零值）。
func nullTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(timeFmt)
}

// nullInt64 把可能未设置的 sol 编号转为可空列值。
func nullInt64(v int64) any {
	if v == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: v, Valid: true}
}

// nullFloat 把可能未设置的 sol 内秒转为可空列值。
func nullFloat(v float64) any {
	if v == 0 {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: v, Valid: true}
}

// nullString 把可选字符串转为可空列值。
func nullString(v string) any {
	if v == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: v, Valid: true}
}

// isUniqueViolation 判断 SQLite 错误是否唯一约束冲突。
func isUniqueViolation(err error) bool {
	var se *sqlite.Error
	if errors.As(err, &se) {
		return strings.Contains(se.Error(), "UNIQUE constraint failed")
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
