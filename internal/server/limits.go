package server

import (
	"gorm.io/gorm"
	"sync"
	"time"
)

// keyLimiter borne les écritures et les lectures API par clé dans une fenêtre.
type keyLimiter struct {
	mu     sync.Mutex
	minute int64
	counts map[int64]int
}

func (l *keyLimiter) allow(id int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	minute := now.Unix() / 60
	if l.counts == nil || l.minute != minute {
		l.minute = minute
		l.counts = make(map[int64]int)
	}
	count, seen := l.counts[id]
	if count >= 120 || (!seen && len(l.counts) >= 4096) {
		return false
	}
	l.counts[id] = count + 1
	return true
}

// consumeAuthLimit conserve le compteur jusque après un redémarrage.
func consumeAuthLimit(db *gorm.DB, scope, bucket string, now, window int64, max int) (bool, error) {
	operation := db.Exec(`INSERT INTO authentication_limits VALUES(?,?,?,1)
 ON CONFLICT(scope,bucket) DO UPDATE SET
 attempts=CASE WHEN window_start<=? THEN 1 ELSE attempts+1 END,
 window_start=CASE WHEN window_start<=? THEN excluded.window_start ELSE window_start END
 WHERE window_start<=? OR attempts<?`, scope, bucket, now, now-window, now-window, now-window, max)
	return operation.RowsAffected == 1, operation.Error
}
