package model

import (
	"testing"
	"time"
)

func TestConvertUTCToSol(t *testing.T) {
	anchor := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	// 锚点本身是 sol 100 起点
	st := ConvertUTCToSol(anchor, anchor, 100)
	if st.Sol != 100 || st.SolSecond != 0 {
		t.Fatalf("anchor: got sol=%d sec=%.3f, want 100/0", st.Sol, st.SolSecond)
	}
	// +1 个完整 sol
	st = ConvertUTCToSol(anchor.Add(time.Duration(SolSeconds*float64(time.Second))), anchor, 100)
	if st.Sol != 101 || st.SolSecond != 0 {
		t.Fatalf("after 1 sol: got sol=%d sec=%.3f, want 101/0", st.Sol, st.SolSecond)
	}
	// 锚点前 1000 秒 → sol 99 的末尾
	st = ConvertUTCToSol(anchor.Add(-1000*time.Second), anchor, 100)
	if st.Sol != 99 {
		t.Fatalf("before anchor: got sol=%d, want 99", st.Sol)
	}
	if st.SolSecond >= SolSeconds || st.SolSecond <= SolSeconds-1001 {
		t.Fatalf("before anchor: sol_second=%.3f out of range", st.SolSecond)
	}
}

func TestConvertSolToUTCRoundTrip(t *testing.T) {
	anchor := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	orig := time.Date(2026, 8, 10, 4, 30, 15, 0, time.UTC)
	st := ConvertUTCToSol(orig, anchor, 100)
	back := ConvertSolToUTC(st, anchor, 100)
	if !back.Equal(orig) {
		t.Fatalf("round trip: got %v want %v (sol=%d sec=%.3f)", back, orig, st.Sol, st.SolSecond)
	}
}

func TestIsSameSolWindow(t *testing.T) {
	a := SolTime{Sol: 100, SolSecond: 100}
	b := SolTime{Sol: 100, SolSecond: 125}
	inside, delta := IsSameSolWindow(a, b, 30)
	if !inside || delta != 25 {
		t.Fatalf("inside window: got inside=%v delta=%.1f", inside, delta)
	}
	c := SolTime{Sol: 100, SolSecond: 200}
	outside, _ := IsSameSolWindow(a, c, 30)
	if outside {
		t.Fatal("expected outside window")
	}
	// 跨 sol
	d := SolTime{Sol: 101, SolSecond: 0}
	e := SolTime{Sol: 100, SolSecond: SolSeconds - 10}
	cross, _ := IsSameSolWindow(d, e, 30)
	if cross {
		t.Fatal("cross-sol should not be same window")
	}
}

func TestNormalizeSolSecond(t *testing.T) {
	got := NormalizeSolSecond(100, SolSeconds+5)
	if got.Sol != 101 || got.SolSecond != 5 {
		t.Fatalf("normalize: got sol=%d sec=%.1f", got.Sol, got.SolSecond)
	}
}
