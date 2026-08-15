package segment

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/idgen/id-gen-service/internal/db"
	"github.com/idgen/id-gen-service/internal/recycle"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
)

type SegmentBuffer struct {
	min    int64
	max    int64
	cur    int64
	step   int64
}

func (b *SegmentBuffer) remaining() int64 {
	return b.max - b.cur
}

func (b *SegmentBuffer) empty() bool {
	return b.cur >= b.max
}

type SegmentManager struct {
	mu          sync.RWMutex
	buffers     map[string]*dualBuffer
	switchCount atomic.Int64
}

type dualBuffer struct {
	current   *SegmentBuffer
	backup    *SegmentBuffer
	prefetching bool
	prefetchMu sync.Mutex
	key        string
}

var (
	manager     *SegmentManager
	managerOnce sync.Once
)

func Init() {
	managerOnce.Do(func() {
		manager = &SegmentManager{
			buffers: make(map[string]*dualBuffer),
		}
		go manager.retentionLoop()
	})
}

func GetManager() *SegmentManager {
	return manager
}

func (sm *SegmentManager) SwitchCount() int64 {
	return sm.switchCount.Load()
}

func (sm *SegmentManager) BufferSwitchCount(key string) int64 {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if db := sm.buffers[key]; db != nil {
		return 0
	}
	return 0
}

func (sm *SegmentManager) GetBufferStatus(key string) map[string]interface{} {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	db, ok := sm.buffers[key]
	if !ok {
		return nil
	}

	db.prefetchMu.Lock()
	defer db.prefetchMu.Unlock()

	status := map[string]interface{}{}
	if db.current != nil {
		status["current_min"] = db.current.min
		status["current_max"] = db.current.max
		status["current_cur"] = db.current.cur
		status["current_remaining"] = db.current.remaining()
	}
	if db.backup != nil {
		status["backup_min"] = db.backup.min
		status["backup_max"] = db.backup.max
		status["backup_cur"] = db.backup.cur
		status["backup_remaining"] = db.backup.remaining()
	}
	status["has_backup"] = db.backup != nil
	status["is_prefetching"] = db.prefetching
	return status
}

func (sm *SegmentManager) NextID(bizKey string) (int64, error) {
	if rcm := recycle.GetManager(); rcm != nil {
		ids, err := rcm.PopIDs(bizKey, 1)
		if err == nil && len(ids) > 0 {
			return ids[0], nil
		}
	}

	db := sm.getOrCreateDualBuffer(bizKey)
	return db.nextID()
}

func (sm *SegmentManager) NextBatchID(bizKey string, count int) ([]int64, error) {
	if count <= 0 {
		return nil, customerr.ErrInvalidParam
	}
	if count > 1000 {
		return nil, customerr.ErrBatchTooLarge
	}

	result := make([]int64, 0, count)
	remaining := count

	if rcm := recycle.GetManager(); rcm != nil {
		ids, err := rcm.PopIDs(bizKey, count)
		if err == nil && len(ids) > 0 {
			result = append(result, ids...)
			remaining -= len(ids)
		}
	}

	if remaining <= 0 {
		return result, nil
	}

	db := sm.getOrCreateDualBuffer(bizKey)
	ids, err := db.nextBatchID(remaining)
	if err != nil {
		return nil, err
	}
	result = append(result, ids...)
	return result, nil
}

func (sm *SegmentManager) getOrCreateDualBuffer(key string) *dualBuffer {
	sm.mu.RLock()
	db, ok := sm.buffers[key]
	sm.mu.RUnlock()
	if ok {
		return db
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()
	if db, ok = sm.buffers[key]; ok {
		return db
	}
	db = &dualBuffer{key: key}
	sm.buffers[key] = db
	return db
}

func (sm *SegmentManager) ResetBuffer(key string) {
	sm.mu.Lock()
	delete(sm.buffers, key)
	sm.mu.Unlock()
}

func (dbuf *dualBuffer) nextID() (int64, error) {
	dbuf.prefetchMu.Lock()
	defer dbuf.prefetchMu.Unlock()

	if dbuf.current == nil {
		buf, step, err := fetchSegmentFromDB(dbuf.key, 0)
		if err != nil {
			return 0, customerr.ErrSegmentExhausted
		}
		dbuf.current = buf
		dbuf.maybeTriggerPrefetch(buf, step)
	}

	if dbuf.current.empty() {
		if dbuf.backup == nil {
			buf, step, err := fetchSegmentFromDB(dbuf.key, 0)
			if err != nil {
				return 0, customerr.ErrSegmentExhausted
			}
			dbuf.current = buf
			dbuf.maybeTriggerPrefetch(buf, step)
		} else {
			dbuf.current = dbuf.backup
			dbuf.backup = nil
			manager.switchCount.Add(1)
			dbuf.maybeTriggerPrefetch(dbuf.current, dbuf.current.step)
		}
	}

	id := dbuf.current.cur
	dbuf.current.cur++
	dbuf.maybeTriggerPrefetch(dbuf.current, dbuf.current.step)
	return id, nil
}

func (dbuf *dualBuffer) nextBatchID(count int) ([]int64, error) {
	dbuf.prefetchMu.Lock()
	defer dbuf.prefetchMu.Unlock()

	ids := make([]int64, 0, count)
	remaining := int64(count)

	for remaining > 0 {
		if dbuf.current == nil {
			buf, step, err := fetchSegmentFromDB(dbuf.key, 0)
			if err != nil {
				return nil, customerr.ErrSegmentExhausted
			}
			dbuf.current = buf
			dbuf.maybeTriggerPrefetch(buf, step)
		}

		avail := dbuf.current.remaining()
		if avail <= 0 {
			if dbuf.backup == nil {
				buf, step, err := fetchSegmentFromDB(dbuf.key, 0)
				if err != nil {
					return nil, customerr.ErrSegmentExhausted
				}
				dbuf.current = buf
				dbuf.maybeTriggerPrefetch(buf, step)
			} else {
				dbuf.current = dbuf.backup
				dbuf.backup = nil
				manager.switchCount.Add(1)
				dbuf.maybeTriggerPrefetch(dbuf.current, dbuf.current.step)
			}
			avail = dbuf.current.remaining()
		}

		take := remaining
		if take > avail {
			take = avail
		}

		start := dbuf.current.cur
		for i := int64(0); i < take; i++ {
			ids = append(ids, start+i)
		}
		dbuf.current.cur += take
		remaining -= take
		dbuf.maybeTriggerPrefetch(dbuf.current, dbuf.current.step)
	}

	return ids, nil
}

func (dbuf *dualBuffer) maybeTriggerPrefetch(buf *SegmentBuffer, step int64) {
	if dbuf.backup != nil {
		return
	}
	total := buf.max - buf.min + 1
	remaining := buf.remaining()
	threshold := total / 5
	if remaining <= threshold && !dbuf.prefetching {
		dbuf.prefetching = true
		go dbuf.doPrefetch(step)
	}
}

func (dbuf *dualBuffer) doPrefetch(step int64) {
	defer func() {
		dbuf.prefetchMu.Lock()
		dbuf.prefetching = false
		dbuf.prefetchMu.Unlock()
	}()

	buf, _, err := fetchSegmentFromDBWithRetry(dbuf.key, step, 3)
	if err != nil {
		log.Printf("[Segment] prefetch failed for key=%s: %v", dbuf.key, err)
		return
	}

	dbuf.prefetchMu.Lock()
	defer dbuf.prefetchMu.Unlock()
	if dbuf.backup == nil {
		dbuf.backup = buf
	}
}

func fetchSegmentFromDB(bizKey string, overrideStep int64) (*SegmentBuffer, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var segment *SegmentBuffer
	var actualStep int64

	err := db.ExecTx(ctx, func(tx pgx.Tx) error {
		var (
			currentMax int64
			dbStep     int64
		)
		err := tx.QueryRow(ctx,
			`SELECT max_id, segment_step FROM business_keys WHERE business_key=$1 FOR UPDATE`,
			bizKey).Scan(&currentMax, &dbStep)
		if err != nil {
			return err
		}

		step := dbStep
		if overrideStep > 0 {
			step = overrideStep
		}
		actualStep = step

		newMax := currentMax + step
		_, err = tx.Exec(ctx,
			`UPDATE business_keys SET max_id=$1, updated_at=NOW() WHERE business_key=$2`,
			newMax, bizKey)
		if err != nil {
			return err
		}

		segment = &SegmentBuffer{
			min:  currentMax + 1,
			max:  newMax,
			cur:  currentMax + 1,
			step: step,
		}
		return nil
	})

	if err != nil {
		return nil, 0, err
	}
	return segment, actualStep, nil
}

func fetchSegmentFromDBWithRetry(bizKey string, step int64, retries int) (*SegmentBuffer, int64, error) {
	var lastErr error
	for i := 0; i < retries; i++ {
		buf, actualStep, err := fetchSegmentFromDB(bizKey, step)
		if err == nil {
			return buf, actualStep, nil
		}
		lastErr = err
		time.Sleep(time.Duration(100*(i+1)) * time.Millisecond)
	}
	return nil, 0, lastErr
}

func (sm *SegmentManager) retentionLoop() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		sm.cleanupIdle()
	}
}

func (sm *SegmentManager) cleanupIdle() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	for key, dbuf := range sm.buffers {
		dbuf.prefetchMu.Lock()
		idle := false
		if dbuf.current != nil && dbuf.current.empty() {
			if dbuf.backup == nil || dbuf.backup.empty() {
				idle = true
			}
		}
		dbuf.prefetchMu.Unlock()
		if idle {
			delete(sm.buffers, key)
		}
	}
}

func (sm *SegmentManager) NextBatchIDWithStart(bizKey string, startID int64, count int) (ids []int64, nearestStart int64, err error) {
	if count <= 0 {
		return nil, 0, customerr.ErrInvalidParam
	}
	if count > 1000 {
		return nil, 0, customerr.ErrBatchTooLarge
	}
	if startID <= 0 {
		return nil, 0, customerr.ErrInvalidParam
	}

	db := sm.getOrCreateDualBuffer(bizKey)
	return db.nextBatchIDWithStart(startID, count)
}

func (dbuf *dualBuffer) nextBatchIDWithStart(startID int64, count int) ([]int64, int64, error) {
	dbuf.prefetchMu.Lock()
	defer dbuf.prefetchMu.Unlock()

	if dbuf.current == nil {
		buf, step, err := fetchSegmentFromDB(dbuf.key, 0)
		if err != nil {
			return nil, 0, customerr.ErrSegmentExhausted
		}
		dbuf.current = buf
		dbuf.maybeTriggerPrefetch(buf, step)
	}

	cur := dbuf.current.cur
	if startID >= cur && startID+int64(count)-1 <= dbuf.current.max {
		ids := make([]int64, 0, count)
		for i := 0; i < count; i++ {
			ids = append(ids, startID+int64(i))
		}
		dbuf.current.cur = startID + int64(count)
		dbuf.maybeTriggerPrefetch(dbuf.current, dbuf.current.step)
		return ids, cur, nil
	}

	nearest := cur
	if startID < cur {
		nearest = cur
	} else if startID > dbuf.current.max {
		if dbuf.backup != nil {
			nearest = dbuf.backup.cur
		} else {
			nearest = dbuf.current.max + 1
		}
	}

	return nil, nearest, customerr.ErrStartIDUnavailable
}

func (sm *SegmentManager) GetCurrentMaxID(bizKey string) int64 {
	db := sm.getOrCreateDualBuffer(bizKey)
	db.prefetchMu.Lock()
	defer db.prefetchMu.Unlock()
	if db.current != nil {
		return db.current.max
	}
	return 0
}
