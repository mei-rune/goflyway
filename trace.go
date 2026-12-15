package goflyway

import (
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// 本文件只用于线上定位 flyway -> goose 转换耗时，不改变任何转换行为。
//
// 用法：
//   - 默认：只打印超过阈值的慢文件（[goflyway-slow]）和每次 Convert 的汇总（[goflyway-summary]）。
//   - GOFLYWAY_TRACE=1：额外打印每个文件的耗时（[goflyway-trace]）。
//   - GOFLYWAY_SLOW_MS=500：调整慢文件阈值（默认 500ms）。

var (
	// TraceEnabled 控制是否输出每个文件的明细。
	TraceEnabled = os.Getenv("GOFLYWAY_TRACE") != ""

	// SlowThreshold 慢文件告警阈值。
	SlowThreshold = 500 * time.Millisecond
)

// 累计计数器。Convert 前后取差值，避免并发 Convert 之间互相污染。
var (
	statSplitNanos     int64 // Split 阶段累计耗时（纳秒）
	statDelimiterRunes int64 // readUntilDelimiter 累计读取的 rune 数
	statDelimiterCalls int64 // readUntilDelimiter 被调用次数（即进入自定义分隔符模式的次数）
)

func init() {
	if v := os.Getenv("GOFLYWAY_SLOW_MS"); v != "" {
		if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
			SlowThreshold = time.Duration(ms) * time.Millisecond
		}
	}
}

// tracef 仅在开启全量追踪时输出。
func tracef(format string, args ...interface{}) {
	if TraceEnabled {
		fmt.Printf("[goflyway-trace] "+format+"\n", args...)
	}
}

// slowf 始终输出，带时间戳，便于和 app 的 JSON 日志按时间对齐。
func slowf(format string, args ...interface{}) {
	fmt.Printf("[goflyway-slow] %s ", time.Now().Format(time.RFC3339))
	fmt.Printf(format+"\n", args...)
}

type profileSnapshot struct {
	SplitNanos     int64
	DelimiterCalls int64
	DelimiterRunes int64
}

func profileSnapshot() profileSnapshot {
	return profileSnapshot{
		SplitNanos:     atomic.LoadInt64(&statSplitNanos),
		DelimiterCalls: atomic.LoadInt64(&statDelimiterCalls),
		DelimiterRunes: atomic.LoadInt64(&statDelimiterRunes),
	}
}

func (s profileSnapshot) diff(o profileSnapshot) profileSnapshot {
	return profileSnapshot{
		SplitNanos:     s.SplitNanos - o.SplitNanos,
		DelimiterCalls: s.DelimiterCalls - o.DelimiterCalls,
		DelimiterRunes: s.DelimiterRunes - o.DelimiterRunes,
	}
}

func (s profileSnapshot) splitDuration() time.Duration {
	return time.Duration(s.SplitNanos)
}
