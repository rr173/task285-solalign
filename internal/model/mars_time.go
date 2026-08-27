package model

import (
	"math"
	"time"
)

// SolSeconds 是火星太阳日（sol）的时长：24h39m35.244s ≈ 88775.244 秒。
const SolSeconds = 88775.244

// SolTime 表示换算后的火星日时标：sol 编号 + sol 内秒。
type SolTime struct {
	Sol       int64   `json:"sol"`
	SolSecond float64 `json:"sol_second"`
}

// ConvertUTCToSol 把 UTC 时刻换算为火星日时标。
// 依据激活日界的锚点：anchorUTC 时刻对应 solNumber 的 00:00。
// 换算公式：elapsed = t - anchor；solOffset = floor(elapsed / SolSeconds)；
// sol = solNumber + solOffset；solSecond = elapsed - solOffset*SolSeconds。
func ConvertUTCToSol(t, anchorUTC time.Time, solNumber int64) SolTime {
	elapsed := t.Sub(anchorUTC).Seconds()
	if elapsed < 0 {
		// 锚点之前：向负方向取整，保证 solSecond ∈ [0, SolSeconds)。
		floors := math.Floor(elapsed / SolSeconds)
		solOffset := int64(floors)
		sec := elapsed - floors*SolSeconds
		return SolTime{Sol: solNumber + solOffset, SolSecond: sec}
	}
	solOffset := int64(elapsed / SolSeconds)
	sec := elapsed - float64(solOffset)*SolSeconds
	return SolTime{Sol: solNumber + solOffset, SolSecond: sec}
}

// ConvertSolToUTC 是 ConvertUTCToSol 的逆运算：把火星日时标还原为 UTC。
func ConvertSolToUTC(st SolTime, anchorUTC time.Time, solNumber int64) time.Time {
	elapsed := float64(st.Sol-solNumber)*SolSeconds + st.SolSecond
	return anchorUTC.Add(time.Duration(elapsed * float64(time.Second)))
}

// IsSameSolWindow 判断两个 sol 时标是否落在同一火星日窗口内。
// 同 sol 且 |solSecond 差| <= windowSecs 视为同窗。
func IsSameSolWindow(a, b SolTime, windowSecs float64) (bool, float64) {
	if a.Sol != b.Sol {
		return false, math.Abs(float64(a.Sol-b.Sol))*SolSeconds + math.Abs(a.SolSecond-b.SolSecond)
	}
	delta := math.Abs(a.SolSecond - b.SolSecond)
	return delta <= windowSecs, delta
}

// NormalizeSolSecond 把任意 sol 内秒规整到 [0, SolSeconds)，可能跨 sol 进位。
func NormalizeSolSecond(sol int64, sec float64) SolTime {
	carry := math.Floor(sec / SolSeconds)
	return SolTime{Sol: sol + int64(carry), SolSecond: sec - carry*SolSeconds}
}
