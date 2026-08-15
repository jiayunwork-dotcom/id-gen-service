package monitor

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	rediscli "github.com/idgen/id-gen-service/internal/redis"
	"github.com/idgen/id-gen-service/pkg/utils"
)

const (
	qpsMinutePrefix    = "idgen:qps:min:"
	segUsagePrefix     = "idgen:seg:usage:"
	switchCountKey     = "idgen:buffer:switch"
	clockRollbackKey   = "idgen:clock:rollback"
	alertKey           = "idgen:alerts"
	dailyEstimateKey   = "idgen:daily_estimate"
)

type Monitor struct {
	nodeIP          string
	qpsCounters     map[string]*atomic.Int64
	qpsMu           sync.RWMutex
	segUsage        atomic.Int64
	switchCounter   atomic.Int64
	clockRollback   atomic.Int64
	alerts          []string
	alertsMu        sync.Mutex
	dailyEstimates  map[string]int64
	dailyMu         sync.RWMutex
}

var (
	instance *Monitor
	once     sync.Once
)

func Init(nodeIP string) {
	once.Do(func() {
		instance = &Monitor{
			nodeIP:         nodeIP,
			qpsCounters:    make(map[string]*atomic.Int64),
			dailyEstimates: make(map[string]int64),
		}
		go instance.flushLoop()
	})
}

func Get() *Monitor {
	return instance
}

func (m *Monitor) RecordQPS(bizKey string, count int64) {
	m.qpsMu.RLock()
	c, ok := m.qpsCounters[bizKey]
	m.qpsMu.RUnlock()
	if !ok {
		m.qpsMu.Lock()
		if c, ok = m.qpsCounters[bizKey]; !ok {
			c = &atomic.Int64{}
			m.qpsCounters[bizKey] = c
		}
		m.qpsMu.Unlock()
	}
	c.Add(count)
}

func (m *Monitor) RecordSegmentUsage(count int64) {
	m.segUsage.Add(count)
}

func (m *Monitor) RecordBufferSwitch(count int64) {
	m.switchCounter.Add(count)
}

func (m *Monitor) RecordClockRollback(count int64) {
	m.clockRollback.Add(count)
}

func (m *Monitor) AddAlert(alert string) {
	m.alertsMu.Lock()
	defer m.alertsMu.Unlock()
	if len(m.alerts) >= 100 {
		m.alerts = m.alerts[1:]
	}
	m.alerts = append(m.alerts, fmt.Sprintf("[%s] %s", time.Now().Format("2006-01-02 15:04:05"), alert))
}

func (m *Monitor) SetDailyEstimate(bizKey string, estimate int64) {
	m.dailyMu.Lock()
	m.dailyEstimates[bizKey] = estimate
	m.dailyMu.Unlock()
}

func (m *Monitor) flushLoop() {
	flushTicker := time.NewTicker(10 * time.Second)
	defer flushTicker.Stop()
	for {
		select {
		case <-flushTicker.C:
			m.flushMetrics()
		}
	}
}

func (m *Monitor) flushMetrics() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	now := utils.CurrentTimestampMillis()
	minuteBucket := (now / 60000) * 60000

	m.qpsMu.Lock()
	counters := make(map[string]int64, len(m.qpsCounters))
	for k, v := range m.qpsCounters {
		counters[k] = v.Swap(0)
	}
	m.qpsMu.Unlock()

	pipe := rediscli.Client.Pipeline()
	for bizKey, count := range counters {
		if count > 0 {
			redisKey := fmt.Sprintf("%s%s:%d", qpsMinutePrefix, bizKey, minuteBucket)
			pipe.IncrBy(ctx, redisKey, count)
			pipe.Expire(ctx, redisKey, 2*time.Hour)
		}
	}

	segUsage := m.segUsage.Swap(0)
	if segUsage > 0 {
		segKey := fmt.Sprintf("%s%s:%d", segUsagePrefix, m.nodeIP, minuteBucket)
		pipe.IncrBy(ctx, segKey, segUsage)
		pipe.Expire(ctx, segKey, 2*time.Hour)
	}

	switchCount := m.switchCounter.Swap(0)
	if switchCount > 0 {
		pipe.HIncrBy(ctx, switchCountKey, fmt.Sprintf("%s:%d", m.nodeIP, minuteBucket), switchCount)
	}

	clockRb := m.clockRollback.Swap(0)
	if clockRb > 0 {
		pipe.HIncrBy(ctx, clockRollbackKey, fmt.Sprintf("%s:%d", m.nodeIP, minuteBucket), clockRb)
	}

	m.checkQPSAlerts(counters)

	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("[Monitor] flush metrics failed: %v", err)
	}
}

func (m *Monitor) checkQPSAlerts(counters map[string]int64) {
	m.dailyMu.RLock()
	defer m.dailyMu.RUnlock()

	for bizKey, count := range counters {
		estimate, ok := m.dailyEstimates[bizKey]
		if !ok || estimate <= 0 {
			continue
		}
		avgPerMin := estimate / 1440
		if avgPerMin <= 0 {
			continue
		}
		if count > avgPerMin*3 {
			alert := fmt.Sprintf("业务[%s] QPS告警: 当前每分钟%d 超过预估日均每分钟%d的3倍", bizKey, count, avgPerMin)
			m.AddAlert(alert)
		}
	}
}

func GetQPSLastHour(bizKey string) ([]map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := utils.CurrentTimestampMillis()
	endBucket := (now / 60000) * 60000
	startBucket := endBucket - 59*60000

	keys := make([]string, 0, 60)
	timestamps := make([]int64, 0, 60)
	for ts := startBucket; ts <= endBucket; ts += 60000 {
		keys = append(keys, fmt.Sprintf("%s%s:%d", qpsMinutePrefix, bizKey, ts))
		timestamps = append(timestamps, ts)
	}

	vals, err := rediscli.Client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}

	result := make([]map[string]interface{}, 0, 60)
	for i, v := range vals {
		qps := int64(0)
		if v != nil {
			if s, ok := v.(string); ok {
				fmt.Sscanf(s, "%d", &qps)
			}
		}
		result = append(result, map[string]interface{}{
			"timestamp": timestamps[i],
			"datetime":  time.UnixMilli(timestamps[i]).Format("2006-01-02 15:04:05"),
			"qps":       qps,
		})
	}
	return result, nil
}

func GetAllBusinessQPSLastHour(bizKeys []string) (map[string][]map[string]interface{}, error) {
	result := make(map[string][]map[string]interface{})
	for _, k := range bizKeys {
		data, err := GetQPSLastHour(k)
		if err != nil {
			continue
		}
		result[k] = data
	}
	return result, nil
}

func GetSegmentUsageLastHour(nodeIP string) ([]map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := utils.CurrentTimestampMillis()
	endBucket := (now / 60000) * 60000
	startBucket := endBucket - 59*60000

	keys := make([]string, 0, 60)
	timestamps := make([]int64, 0, 60)
	for ts := startBucket; ts <= endBucket; ts += 60000 {
		keys = append(keys, fmt.Sprintf("%s%s:%d", segUsagePrefix, nodeIP, ts))
		timestamps = append(timestamps, ts)
	}

	vals, err := rediscli.Client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}

	result := make([]map[string]interface{}, 0, 60)
	for i, v := range vals {
		usage := int64(0)
		if v != nil {
			if s, ok := v.(string); ok {
				fmt.Sscanf(s, "%d", &usage)
			}
		}
		result = append(result, map[string]interface{}{
			"timestamp": timestamps[i],
			"datetime":  time.UnixMilli(timestamps[i]).Format("2006-01-02 15:04:05"),
			"usage":     usage,
		})
	}
	return result, nil
}

func GetBufferSwitches() (map[string]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	data, err := rediscli.Client.HGetAll(ctx, switchCountKey).Result()
	if err != nil {
		return nil, err
	}
	result := make(map[string]int64)
	for k, v := range data {
		var n int64
		fmt.Sscanf(v, "%d", &n)
		result[k] = n
	}
	return result, nil
}

func GetClockRollbacks() (map[string]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	data, err := rediscli.Client.HGetAll(ctx, clockRollbackKey).Result()
	if err != nil {
		return nil, err
	}
	result := make(map[string]int64)
	for k, v := range data {
		var n int64
		fmt.Sscanf(v, "%d", &n)
		result[k] = n
	}
	return result, nil
}

func (m *Monitor) GetAlerts() []string {
	m.alertsMu.Lock()
	defer m.alertsMu.Unlock()
	out := make([]string, len(m.alerts))
	copy(out, m.alerts)
	return out
}
