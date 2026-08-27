package store

import (
	"context"
	"database/sql"

	"task285-solalign/internal/model"
)

// ClockStore 提供 clock_packets 表的读写。
type ClockStore struct{ db *DB }

// NewClockStore 构造 ClockStore。
func NewClockStore(db *DB) *ClockStore { return &ClockStore{db: db} }

// Create 插入时钟包。
func (s *ClockStore) Create(ctx context.Context, c *model.ClockPacket) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO clock_packets(id,run_id,payload_id,boot_id,local_time,utc_time,offset_secs,applied,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		c.ID, c.RunID, c.PayloadID, c.BootID,
		c.LocalTime.UTC().Format(timeFmt), c.UTCTime.UTC().Format(timeFmt),
		c.OffsetSecs, boolInt(c.Applied), c.CreatedAt.UTC().Format(timeFmt))
	return mapUniqueErr(err, "clock_packets")
}

// Get 按 ID 查询时钟包。
func (s *ClockStore) Get(ctx context.Context, id string) (*model.ClockPacket, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,payload_id,boot_id,local_time,utc_time,offset_secs,applied,created_at
		 FROM clock_packets WHERE id=?`, id)
	return scanClock(row)
}

// ListByRun 列出运行下全部时钟包。
func (s *ClockStore) ListByRun(ctx context.Context, runID string) ([]*model.ClockPacket, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,payload_id,boot_id,local_time,utc_time,offset_secs,applied,created_at
		 FROM clock_packets WHERE run_id=? ORDER BY payload_id, boot_id, created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanClocks(rows)
}

// ListByPayload 列出载荷下全部时钟包（按 boot_id 升序）。
func (s *ClockStore) ListByPayload(ctx context.Context, runID, payloadID string) ([]*model.ClockPacket, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,payload_id,boot_id,local_time,utc_time,offset_secs,applied,created_at
		 FROM clock_packets WHERE run_id=? AND payload_id=? ORDER BY boot_id, created_at`, runID, payloadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanClocks(rows)
}

// LatestByBoot 返回载荷指定 boot 的最新时钟包；无则返回 nil,nil。
func (s *ClockStore) LatestByBoot(ctx context.Context, runID, payloadID string, bootID int64) (*model.ClockPacket, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,payload_id,boot_id,local_time,utc_time,offset_secs,applied,created_at
		 FROM clock_packets WHERE run_id=? AND payload_id=? AND boot_id=?
		 ORDER BY created_at DESC LIMIT 1`, runID, payloadID, bootID)
	c, err := scanClock(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err == model.ErrNotFound {
		return nil, nil
	}
	return c, err
}

// LatestAny 返回载荷任意 boot 的最新时钟包（用于校验偏移循环）。
func (s *ClockStore) LatestAny(ctx context.Context, runID, payloadID string) (*model.ClockPacket, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,payload_id,boot_id,local_time,utc_time,offset_secs,applied,created_at
		 FROM clock_packets WHERE run_id=? AND payload_id=?
		 ORDER BY created_at DESC LIMIT 1`, runID, payloadID)
	c, err := scanClock(row)
	if err == model.ErrNotFound {
		return nil, nil
	}
	return c, err
}

// MarkApplied 标记时钟包已被换算使用。
func (s *ClockStore) MarkApplied(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE clock_packets SET applied=1 WHERE id=?`, id)
	return err
}

// MarkUnapplied 清除时钟包的已应用标记（隔离后触发重算）。
func (s *ClockStore) MarkUnapplied(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE clock_packets SET applied=0 WHERE id=?`, id)
	return err
}

func scanClocks(rows *sql.Rows) ([]*model.ClockPacket, error) {
	var out []*model.ClockPacket
	for rows.Next() {
		c, err := scanClock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanClock(row scanner) (*model.ClockPacket, error) {
	var c model.ClockPacket
	var localTime, utcTime, createdAt string
	var applied int
	if err := row.Scan(&c.ID, &c.RunID, &c.PayloadID, &c.BootID,
		&localTime, &utcTime, &c.OffsetSecs, &applied, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	c.LocalTime, _ = ParseTime(localTime)
	c.UTCTime, _ = ParseTime(utcTime)
	c.CreatedAt, _ = ParseTime(createdAt)
	c.Applied = applied != 0
	return &c, nil
}
