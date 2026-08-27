// Package store 提供基于 SQLite 的持久化实现。
// 使用纯 Go 驱动 modernc.org/sqlite（CGO 无关），版本与 component-versions.json 锁定。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// DB 包装 sql.DB 与迁移状态。
type DB struct {
	*sql.DB
}

// Open 打开（必要时创建）SQLite 数据库并执行迁移。
func Open(path string) (*DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)", path)
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(32)
	sqldb.SetMaxIdleConns(32)
	db := &DB{sqldb}
	if err := db.migrate(context.Background()); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return db, nil
}

// migrate 按顺序执行建表语句；用 user_version 记录迁移版本。
func (db *DB) migrate(ctx context.Context) error {
	var ver int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&ver); err != nil {
		return err
	}
	if ver >= 1 {
		return nil
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS runs (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			mission TEXT NOT NULL,
			status TEXT NOT NULL,
			window_secs REAL NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			frame_count INTEGER NOT NULL DEFAULT 0,
			event_count INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS payloads (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			name TEXT NOT NULL,
			kind TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS frames (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			payload_id TEXT NOT NULL REFERENCES payloads(id),
			seq INTEGER NOT NULL,
			boot_id INTEGER NOT NULL,
			local_time TEXT NOT NULL,
			metric TEXT NOT NULL,
			value REAL NOT NULL,
			status TEXT NOT NULL,
			utc_time TEXT,
			sol INTEGER,
			sol_second REAL,
			clock_id TEXT,
			is_mismatch INTEGER NOT NULL DEFAULT 0,
			UNIQUE(run_id, payload_id, seq)
		)`,
		`CREATE TABLE IF NOT EXISTS clock_packets (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			payload_id TEXT NOT NULL REFERENCES payloads(id),
			boot_id INTEGER NOT NULL,
			local_time TEXT NOT NULL,
			utc_time TEXT NOT NULL,
			offset_secs REAL NOT NULL,
			applied INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS datelines (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			anchor_utc TEXT NOT NULL,
			sol_number INTEGER NOT NULL,
			active INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS association_events (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			frame_a_id TEXT NOT NULL REFERENCES frames(id),
			frame_b_id TEXT NOT NULL REFERENCES frames(id),
			sol INTEGER NOT NULL,
			delta_secs REAL NOT NULL,
			status TEXT NOT NULL,
			reason TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS snapshots (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			version INTEGER NOT NULL,
			status TEXT NOT NULL,
			frame_count INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			published_at TEXT,
			UNIQUE(run_id, version)
		)`,
		`CREATE TABLE IF NOT EXISTS snapshot_frames (
			snapshot_id TEXT NOT NULL REFERENCES snapshots(id),
			frame_id TEXT NOT NULL REFERENCES frames(id),
			PRIMARY KEY(snapshot_id, frame_id)
		)`,
		`CREATE TABLE IF NOT EXISTS snapshot_clocks (
			snapshot_id TEXT NOT NULL REFERENCES snapshots(id),
			clock_id TEXT NOT NULL REFERENCES clock_packets(id),
			PRIMARY KEY(snapshot_id, clock_id)
		)`,
		`CREATE TABLE IF NOT EXISTS snapshot_events (
			snapshot_id TEXT NOT NULL REFERENCES snapshots(id),
			event_id TEXT NOT NULL REFERENCES association_events(id),
			PRIMARY KEY(snapshot_id, event_id)
		)`,
		`CREATE TABLE IF NOT EXISTS quarantines (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			clock_id TEXT NOT NULL REFERENCES clock_packets(id),
			payload_id TEXT NOT NULL REFERENCES payloads(id),
			reason TEXT NOT NULL,
			affected_frames TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			resolved_at TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_frames_run ON frames(run_id, status)`,
		`CREATE INDEX IF NOT EXISTS idx_frames_payload ON frames(run_id, payload_id, boot_id)`,
		`CREATE INDEX IF NOT EXISTS idx_clock_run ON clock_packets(run_id, payload_id, boot_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_run ON association_events(run_id, status)`,
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Now 返回统一格式化的当前时间字符串。
func Now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// ParseTime 解析库中存储的时间字符串。
func ParseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}
