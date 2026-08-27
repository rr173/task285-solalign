// 命令 solalign 启动行星车科学载荷时标对齐服务。
//
// 用法：
//
//	go run ./cmd/solalign --addr :8080 --db solalign.db
//	go run ./cmd/solalign --smoke-test            # 不启动长驻服务，自检后退出
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"task285-solalign/internal/httpapi"
	"task285-solalign/internal/model"
	"task285-solalign/internal/service"
	"task285-solalign/internal/store"
)

func main() {
	var (
		addr      = flag.String("addr", ":8080", "listen address")
		dbPath    = flag.String("db", "solalign.db", "sqlite database path")
		smokeTest = flag.Bool("smoke-test", false, "run smoke test and exit")
	)
	flag.Parse()

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	app := service.New(db)
	if *smokeTest {
		if err := runSmokeTest(context.Background(), app, *dbPath); err != nil {
			log.Fatalf("smoke test failed: %v", err)
		}
		fmt.Println("smoke-test OK")
		return
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(app).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("solalign listening on %s (db=%s)", *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}

// runSmokeTest 执行端到端自检：
//  1. 在临时数据库上创建运行、注册载荷、添加日界、注册时钟包；
//  2. 写入帧并换算、关联、复核、发布快照；
//  3. 关闭并重新打开同一数据库，验证持久化与重启恢复。
func runSmokeTest(ctx context.Context, app *service.App, dbPath string) error {
	// 使用临时库文件，避免污染正式库
	smokeDB := dbPath + ".smoke"
	_ = os.Remove(smokeDB)

	db, err := store.Open(smokeDB)
	if err != nil {
		return fmt.Errorf("open smoke db: %w", err)
	}
	smokeApp := service.New(db)

	// 1. 创建运行与载荷
	run, err := smokeApp.CreateRun(ctx, "smoke-run", "perseverance-2026", 30)
	if err != nil {
		return fmt.Errorf("create run: %w", err)
	}
	if run.Status != "receiving" {
		return fmt.Errorf("run status = %s, want receiving", run.Status)
	}
	temp, err := smokeApp.RegisterPayload(ctx, run.ID, "mastcam-temp", "temperature")
	if err != nil {
		return fmt.Errorf("register temp payload: %w", err)
	}
	spec, err := smokeApp.RegisterPayload(ctx, run.ID, "supercam-spectrum", "spectrum")
	if err != nil {
		return fmt.Errorf("register spectrum payload: %w", err)
	}

	// 2. 添加日界：UTC 锚点 2026-08-01T00:00:00Z = sol 100 起点
	anchor := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if _, err := smokeApp.AddDateline(ctx, run.ID, anchor, 100); err != nil {
		return fmt.Errorf("add dateline: %w", err)
	}

	// 3. 注册时钟包：两个载荷 boot 0，offset 使得本地时间+3600s = UTC
	baseLocal := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	baseUTC := baseLocal.Add(3600 * time.Second)
	if _, err := smokeApp.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: temp.ID, BootID: 0, LocalTime: baseLocal, UTCTime: baseUTC,
	}); err != nil {
		return fmt.Errorf("register temp clock: %w", err)
	}
	if _, err := smokeApp.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: spec.ID, BootID: 0, LocalTime: baseLocal, UTCTime: baseUTC,
	}); err != nil {
		return fmt.Errorf("register spec clock: %w", err)
	}

	// 4. 写入帧（同窗口）
	ing, err := smokeApp.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: temp.ID, Seq: 1, BootID: 0,
		LocalTime: baseLocal.Add(100 * time.Second), Metric: "temp", Value: 280.5,
	})
	if err != nil {
		return fmt.Errorf("ingest temp frame: %w", err)
	}
	if !ing.Created {
		return fmt.Errorf("first temp frame not created")
	}
	if _, err := smokeApp.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: spec.ID, Seq: 1, BootID: 0,
		LocalTime: baseLocal.Add(110 * time.Second), Metric: "flux", Value: 1.2e3,
	}); err != nil {
		return fmt.Errorf("ingest spec frame: %w", err)
	}

	// 5. 换算
	conv, err := smokeApp.Calibrator.ConvertAll(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("convert: %w", err)
	}
	if len(conv) != 2 {
		return fmt.Errorf("converted %d frames, want 2", len(conv))
	}
	for _, c := range conv {
		if c.Status != "converted" {
			return fmt.Errorf("frame %s status = %s, want converted (%s)", c.FrameID, c.Status, c.Error)
		}
	}

	// 6. 关联：两帧 delta 10s <= 30s 窗口 → same_sol
	assoc, err := smokeApp.Aligner.Associate(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("associate: %w", err)
	}
	if assoc.Matched != 1 {
		return fmt.Errorf("matched = %d, want 1", assoc.Matched)
	}

	// 7. 复核确认
	events, err := smokeApp.Events.ListByRun(ctx, run.ID)
	if err != nil || len(events) == 0 {
		return fmt.Errorf("list events: %v (n=%d)", err, len(events))
	}
	if _, err := smokeApp.Aligner.Review(ctx, events[0].ID, true, "same sol window"); err != nil {
		return fmt.Errorf("review event: %w", err)
	}

	// 8. 发布快照
	snap, err := smokeApp.PublishRun(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("publish run: %w", err)
	}
	if snap.Status != "published" {
		return fmt.Errorf("snapshot status = %s, want published", snap.Status)
	}

	// 9. 关闭并重开同一数据库，验证重启恢复
	firstRunID := run.ID
	firstSnapID := snap.ID
	firstEventCount := 0
	if events, err := smokeApp.Events.ListByRun(ctx, firstRunID); err == nil {
		firstEventCount = len(events)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("close smoke db: %w", err)
	}
	db2, err := store.Open(smokeDB)
	if err != nil {
		return fmt.Errorf("reopen smoke db: %w", err)
	}
	defer db2.Close()
	app2 := service.New(db2)
	restored, err := app2.Runs.Get(ctx, firstRunID)
	if err != nil {
		return fmt.Errorf("restored run missing: %w", err)
	}
	if restored.Status != "published" {
		return fmt.Errorf("restored run status = %s, want published", restored.Status)
	}
	restoredSnap, err := app2.Snapshot.Get(ctx, firstSnapID)
	if err != nil {
		return fmt.Errorf("restored snapshot missing: %w", err)
	}
	if restoredSnap.FrameCount != 2 {
		return fmt.Errorf("restored snapshot frames = %d, want 2", restoredSnap.FrameCount)
	}
	restoredEvents, err := app2.Events.ListByRun(ctx, firstRunID)
	if err != nil || len(restoredEvents) != firstEventCount {
		return fmt.Errorf("restored events mismatch: n=%d want=%d err=%v", len(restoredEvents), firstEventCount, err)
	}
	// 幂等：重开后可继续写入（新帧 seq 2）
	if _, err := app2.Ingest.Ingest(ctx, &model.Frame{
		RunID: firstRunID, PayloadID: temp.ID, Seq: 2, BootID: 0,
		LocalTime: baseLocal.Add(200 * time.Second), Metric: "temp", Value: 281.0,
	}); err != nil {
		return fmt.Errorf("ingest after restart: %w", err)
	}
	return nil
}
