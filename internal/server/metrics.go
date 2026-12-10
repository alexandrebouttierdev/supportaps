package server

import (
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/gin-gonic/gin"
)

type metrics struct {
	started            time.Time
	requests, failures atomic.Uint64
	secondsMicro       atomic.Int64
}

func (s *server) metricsSnapshot(c *gin.Context) {
	if c.GetString("host") != s.config.AdminHost || s.config.MetricsDigest == "" {
		fail(c, 404, "Ressource introuvable.")
		return
	}
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || len(token) < 32 || len(token) > 256 || !security.SameDigest(security.Digest(token), s.config.MetricsDigest) {
		fail(c, 401, "Authentification requise.")
		return
	}
	var queue struct{ Pending, Failed int64 }
	if err := s.db.WithContext(c.Request.Context()).Raw(`SELECT COUNT(CASE WHEN state='pending' THEN 1 END) AS pending,
  COUNT(CASE WHEN state='failed' THEN 1 END) AS failed FROM email_outbox`).Scan(&queue).Error; err != nil {
		result(c, err)
		return
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	data := fmt.Appendf(nil, `supportops_uptime_seconds %.3f
supportops_http_requests_total %d
supportops_http_errors_total %d
supportops_http_request_duration_seconds_sum %.6f
supportops_email_pending %d
supportops_email_failed %d
supportops_go_heap_alloc_bytes %d
supportops_go_goroutines %d
`, time.Since(s.measurements.started).Seconds(), s.measurements.requests.Load(), s.measurements.failures.Load(),
		float64(s.measurements.secondsMicro.Load())/1e6, queue.Pending, queue.Failed, memory.HeapAlloc, runtime.NumGoroutine())
	c.Data(200, "text/plain; version=0.0.4; charset=utf-8", data)
}
