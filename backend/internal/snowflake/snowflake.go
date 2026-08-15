package snowflake

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/idgen/id-gen-service/internal/config"
	"github.com/idgen/id-gen-service/internal/db"
	"github.com/idgen/id-gen-service/pkg/errors"
	"github.com/idgen/id-gen-service/pkg/utils"
)

const (
	Epoch              int64 = 1704067200000
	WorkerIDBits       uint8 = 10
	SequenceBits       uint8 = 12
	MaxWorkerID        int64 = -1 ^ (-1 << WorkerIDBits)
	MaxSequence        int64 = -1 ^ (-1 << SequenceBits)
	WorkerIDShift      uint8 = SequenceBits
	TimestampShift     uint8 = WorkerIDBits + SequenceBits
	HeartbeatInterval  int64 = 10
	HeartbeatTimeout   int64 = 30
	MaxClockWaitMillis int64 = 5000
)

type Generator struct {
	mu          sync.Mutex
	workerID    int64
	sequence    int64
	lastTs      int64
	nodeIP      string
	ctx         context.Context
	cancel      context.CancelFunc
	clockAlerts chan struct{}
}

var (
	instance *Generator
	once     sync.Once
)

func Init(cfg *config.ServerConfig) error {
	var initErr error
	once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())

		gen := &Generator{
			nodeIP:      cfg.NodeIP,
			sequence:    0,
			lastTs:      -1,
			ctx:         ctx,
			cancel:      cancel,
			clockAlerts: make(chan struct{}, 16),
		}

		workerID, err := gen.registerWorkerID()
		if err != nil {
			initErr = fmt.Errorf("register worker id failed: %w", err)
			return
		}
		gen.workerID = workerID
		log.Printf("[Snowflake] registered workerID=%d for node=%s", workerID, cfg.NodeIP)

		go gen.startHeartbeat()
		go gen.monitorClockAlerts()

		instance = gen
	})
	return initErr
}

func Get() *Generator {
	return instance
}

func Shutdown() {
	if instance != nil {
		instance.cancel()
		close(instance.clockAlerts)
		if instance.workerID >= 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, _ = db.Pool.Exec(ctx,
				"UPDATE worker_nodes SET status='offline' WHERE worker_id=$1",
				instance.workerID)
		}
	}
}

func (g *Generator) registerWorkerID() (int64, error) {
	ctx := context.Background()

	var recycleID int64
	err := db.Pool.QueryRow(ctx,
		`SELECT worker_id FROM worker_nodes 
		 WHERE status='offline' OR heartbeat_at < NOW() - INTERVAL '30 seconds'
		 ORDER BY heartbeat_at ASC LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&recycleID)

	if err == nil {
		_, err = db.Pool.Exec(ctx,
			`UPDATE worker_nodes SET node_ip=$1, heartbeat_at=NOW(), status='online', registered_at=NOW() 
			 WHERE worker_id=$2`,
			g.nodeIP, recycleID)
		if err == nil {
			return recycleID, nil
		}
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return -1, err
	}
	defer tx.Rollback(ctx)

	var maxID int64
	err = tx.QueryRow(ctx, "SELECT COALESCE(MAX(worker_id), -1) FROM worker_nodes").Scan(&maxID)
	if err != nil {
		return -1, err
	}

	for candidate := maxID + 1; candidate <= MaxWorkerID; candidate++ {
		var exists bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM worker_nodes WHERE worker_id=$1)", candidate).Scan(&exists)
		if err != nil {
			return -1, err
		}
		if !exists {
			_, err = tx.Exec(ctx,
				`INSERT INTO worker_nodes (worker_id, node_ip, heartbeat_at, registered_at, status) 
				 VALUES ($1, $2, NOW(), NOW(), 'online')`,
				candidate, g.nodeIP)
			if err == nil {
				if err = tx.Commit(ctx); err != nil {
					return -1, err
				}
				return candidate, nil
			}
		}
	}

	return -1, fmt.Errorf("no available worker id (all 1024 used)")
}

func (g *Generator) startHeartbeat() {
	ticker := time.NewTicker(time.Duration(HeartbeatInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-g.ctx.Done():
			return
		case <-ticker.C:
			g.doHeartbeat()
		}
	}
}

func (g *Generator) doHeartbeat() {
	ctx, cancel := context.WithTimeout(g.ctx, 3*time.Second)
	defer cancel()

	var existingIP string
	err := db.Pool.QueryRow(ctx,
		"SELECT node_ip FROM worker_nodes WHERE worker_id=$1", g.workerID).Scan(&existingIP)

	if err != nil {
		if err == pgx.ErrNoRows {
			log.Printf("[Snowflake] workerID=%d lost, re-registering...", g.workerID)
			g.reRegister()
			return
		}
		log.Printf("[Snowflake] heartbeat query failed: %v", err)
		return
	}

	if existingIP != g.nodeIP {
		log.Printf("[Snowflake] workerID=%d conflict (taken by %s), re-registering...", g.workerID, existingIP)
		g.reRegister()
		return
	}

	_, err = db.Pool.Exec(ctx,
		"UPDATE worker_nodes SET heartbeat_at=NOW(), status='online' WHERE worker_id=$1 AND node_ip=$2",
		g.workerID, g.nodeIP)
	if err != nil {
		log.Printf("[Snowflake] heartbeat update failed: %v", err)
	}
}

func (g *Generator) reRegister() {
	g.mu.Lock()
	defer g.mu.Unlock()

	newID, err := g.registerWorkerID()
	if err != nil {
		log.Printf("[Snowflake] re-register failed: %v", err)
		return
	}
	log.Printf("[Snowflake] re-registered new workerID=%d (old=%d)", newID, g.workerID)
	g.workerID = newID
}

func (g *Generator) WorkerID() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.workerID
}

func (g *Generator) NextID() (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	ts := utils.CurrentTimestampMillis()

	if ts < g.lastTs {
		backward := g.lastTs - ts
		if backward <= 5 {
			time.Sleep(time.Duration(backward) * time.Millisecond)
			ts = utils.CurrentTimestampMillis()
		} else {
			waited := int64(0)
			for ts < g.lastTs && waited < MaxClockWaitMillis {
				select {
				case g.clockAlerts <- struct{}{}:
				default:
				}
				time.Sleep(1 * time.Millisecond)
				waited++
				ts = utils.CurrentTimestampMillis()
			}
			if ts < g.lastTs {
				select {
				case g.clockAlerts <- struct{}{}:
				default:
				}
				return 0, errors.ErrClockWaitTimeout
			}
		}
	}

	if ts == g.lastTs {
		g.sequence = (g.sequence + 1) & MaxSequence
		if g.sequence == 0 {
			deadline := ts + 1
			for ts < deadline {
				time.Sleep(100 * time.Microsecond)
				ts = utils.CurrentTimestampMillis()
			}
		}
	} else {
		g.sequence = 0
	}

	g.lastTs = ts

	id := ((ts - Epoch) << TimestampShift) |
		(g.workerID << WorkerIDShift) |
		g.sequence

	return id, nil
}

func (g *Generator) NextBatchID(count int) ([]int64, error) {
	if count <= 0 {
		return nil, errors.ErrInvalidParam
	}
	if count > 1000 {
		return nil, errors.ErrBatchTooLarge
	}

	ids := make([]int64, 0, count)
	for i := 0; i < count; i++ {
		id, err := g.NextID()
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func DecodeID(id int64) (ts int64, workerID int64, seq int64) {
	seq = id & MaxSequence
	workerID = (id >> TimestampShift) & MaxWorkerID
	ts = (id >> TimestampShift) + Epoch
	return
}

func (g *Generator) monitorClockAlerts() {
	alertCooldown := int64(0)
	for range g.clockAlerts {
		now := utils.CurrentTimestampMillis()
		if now-alertCooldown > 60000 {
			alertCooldown = now
			log.Printf("[ALERT][Snowflake] clock rollback detected on node %s (workerID=%d)", g.nodeIP, g.workerID)
		}
	}
}

func RecycleWorkerID(workerID int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := db.Pool.Exec(ctx,
		"UPDATE worker_nodes SET status='offline' WHERE worker_id=$1", workerID)
	return err
}

func ListWorkerNodes() ([]map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := db.Pool.Query(ctx,
		`SELECT worker_id, node_ip, heartbeat_at, registered_at, status,
		 CASE WHEN heartbeat_at < NOW() - INTERVAL '30 seconds' THEN 'offline' ELSE status END as real_status
		 FROM worker_nodes ORDER BY worker_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []map[string]interface{}
	for rows.Next() {
		var (
			workerID     int
			nodeIP       string
			heartbeatAt  time.Time
			registeredAt time.Time
			status       string
			realStatus   string
		)
		if err := rows.Scan(&workerID, &nodeIP, &heartbeatAt, &registeredAt, &status, &realStatus); err != nil {
			continue
		}
		result = append(result, map[string]interface{}{
			"worker_id":     workerID,
			"node_ip":       nodeIP,
			"heartbeat_at":  heartbeatAt,
			"registered_at": registeredAt,
			"status":        realStatus,
			"is_online":     realStatus == "online",
		})
	}
	return result, nil
}
