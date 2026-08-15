package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/idgen/id-gen-service/internal/business"
	"github.com/idgen/id-gen-service/internal/db"
	"github.com/idgen/id-gen-service/internal/model"
	"github.com/idgen/id-gen-service/internal/quota"
	"github.com/idgen/id-gen-service/internal/recycle"
	rediscli "github.com/idgen/id-gen-service/internal/redis"
	"github.com/idgen/id-gen-service/internal/segment"
	"github.com/idgen/id-gen-service/internal/snowflake"
	"github.com/idgen/id-gen-service/pkg/utils"
)

const (
	alertPubSubChannel     = "idgen:alerts:pubsub"
	analysisRatePrefix     = "idgen:analysis:rate:"
	analysisSegRatePrefix  = "idgen:analysis:segrate:"
	analysisSkipPrefix     = "idgen:analysis:skip:"
	analysisTimeDistPrefix = "idgen:analysis:timedist:"
	analysis24hRetention   = 24 * time.Hour
)

type AnalysisEngine struct {
	ctx         context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	alertSubs   map[chan *model.AlertEvent]struct{}
	lastIDs     map[string]int64
	lastIDMu    sync.Mutex
	idBuffer    map[string][]int64
	idBufferMu  sync.Mutex
	idWindow    map[string][]int64
	idWindowMu  sync.Mutex
	running     bool
}

var (
	engine *AnalysisEngine
	once   sync.Once
)

func Init() {
	once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		engine = &AnalysisEngine{
			ctx:       ctx,
			cancel:    cancel,
			alertSubs: make(map[chan *model.AlertEvent]struct{}),
			lastIDs:   make(map[string]int64),
			idBuffer:  make(map[string][]int64),
			idWindow:  make(map[string][]int64),
			running:   true,
		}
		go engine.analysisLoop()
		go engine.subscribeRedisAlerts()
		log.Println("[Analysis] engine started")
	})
}

func Get() *AnalysisEngine {
	return engine
}

func Shutdown() {
	if engine != nil {
		engine.running = false
		engine.cancel()
	}
}

func (e *AnalysisEngine) RecordGeneratedID(bizKey string, id int64, strategy model.StrategyType) {
	e.idWindowMu.Lock()
	if strategy == model.StrategySegment {
		window, ok := e.idWindow[bizKey]
		if !ok {
			window = make([]int64, 0, 100)
		}
		window = append(window, id)
		if len(window) > 100 {
			window = window[len(window)-100:]
		}
		e.idWindow[bizKey] = window
	}
	e.idWindowMu.Unlock()

	if strategy == model.StrategySnowflake {
		e.idBufferMu.Lock()
		buf, ok := e.idBuffer[bizKey]
		if !ok {
			buf = make([]int64, 0, 100)
		}
		buf = append(buf, id)
		if len(buf) > 100 {
			buf = buf[len(buf)-100:]
		}
		e.idBuffer[bizKey] = buf
		e.idBufferMu.Unlock()
	}
}

func (e *AnalysisEngine) analysisLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for e.running {
		select {
		case <-ticker.C:
			e.doAnalysis()
		case <-e.ctx.Done():
			return
		}
	}
}

func (e *AnalysisEngine) doAnalysis() {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		log.Printf("[Analysis] list business keys failed: %v", err)
		return
	}

	now := utils.CurrentTimestampMillis()
	minuteBucket := (now / 60000) * 60000

	for _, bk := range keys {
		e.aggregateQPS(bk.BusinessKey, minuteBucket)

		if bk.StrategyType == model.StrategySegment {
			e.aggregateSegmentRate(bk.BusinessKey, minuteBucket, bk.SegmentStep)
			e.detectSkipNumbers(bk.BusinessKey, bk.SegmentStep)
		}

		if bk.StrategyType == model.StrategySnowflake {
			e.detectTimeDistribution(bk.BusinessKey)
		}
	}

	e.detectSpikes(keys, minuteBucket)
	e.detectQuotaWarnings(keys)
}

func (e *AnalysisEngine) aggregateQPS(bizKey string, minuteBucket int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	qpsKey := fmt.Sprintf("%s%s:%d", analysisRatePrefix, bizKey, minuteBucket)
	countKey := fmt.Sprintf("idgen:qps:min:%s:%d", bizKey, minuteBucket)

	val, err := rediscli.Client.Get(ctx, countKey).Int64()
	if err != nil {
		val = 0
	}

	rediscli.Client.Set(ctx, qpsKey, val, analysis24hRetention)
}

func (e *AnalysisEngine) aggregateSegmentRate(bizKey string, minuteBucket int64, step int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	segKey := fmt.Sprintf("%s%s:%d", analysisSegRatePrefix, bizKey, minuteBucket)

	mgr := segment.GetManager()
	if mgr != nil {
		status := mgr.GetBufferStatus(bizKey)
		if status != nil {
			remaining, _ := status["current_remaining"].(int64)
			usedPct := 0.0
			if step > 0 {
				usedPct = float64(step-remaining) / float64(step) * 100
			}
			data := map[string]interface{}{
				"remaining":     remaining,
				"used_pct":      usedPct,
				"step":          step,
				"minute_bucket": minuteBucket,
			}
			jsonBytes, _ := json.Marshal(data)
			rediscli.Client.Set(ctx, segKey, string(jsonBytes), analysis24hRetention)
		}
	}
}

func (e *AnalysisEngine) detectSkipNumbers(bizKey string, step int64) {
	e.idWindowMu.Lock()
	window := make([]int64, len(e.idWindow[bizKey]))
	copy(window, e.idWindow[bizKey])
	e.idWindowMu.Unlock()

	if len(window) < 2 {
		return
	}

	threshold := step * 10 / 100
	if threshold < 1 {
		threshold = 1
	}

	for i := 1; i < len(window); i++ {
		gap := window[i] - window[i-1] - 1
		if gap > threshold {
			ctx := map[string]interface{}{
				"previous_id": window[i-1],
				"current_id":  window[i],
				"gap":         gap,
				"step":        step,
				"threshold":   threshold,
			}
			evt := e.createAlert(
				bizKey,
				model.AlertTypeSkipNumber,
				model.AlertSeverityWarning,
				fmt.Sprintf("号段跳号检测: 业务[%s] 检测到ID跳号缺口=%d 超过阈值=%d(步长的10%%)", bizKey, gap, threshold),
				ctx,
			)
			e.storeAndPublishAlert(evt)
			e.recordSkip(bizKey)
		}
	}

	e.idWindowMu.Lock()
	e.idWindow[bizKey] = nil
	e.idWindowMu.Unlock()
}

func (e *AnalysisEngine) recordSkip(bizKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	now := utils.CurrentTimestampMillis()
	hourBucket := (now / 3600000) * 3600000
	key := fmt.Sprintf("%s%s:%d", analysisSkipPrefix, bizKey, hourBucket)
	rediscli.Client.Incr(ctx, key)
	rediscli.Client.Expire(ctx, key, analysis24hRetention)
}

func (e *AnalysisEngine) detectTimeDistribution(bizKey string) {
	e.idBufferMu.Lock()
	buf := make([]int64, len(e.idBuffer[bizKey]))
	copy(buf, e.idBuffer[bizKey])
	e.idBufferMu.Unlock()

	if len(buf) < 100 {
		return
	}

	minTs := int64(1<<63 - 1)
	maxTs := int64(-1)
	for _, id := range buf {
		ts, _, _ := snowflake.DecodeID(id)
		if ts < minTs {
			minTs = ts
		}
		if ts > maxTs {
			maxTs = ts
		}
	}

	spanMs := maxTs - minTs
	if spanMs > 10000 {
		ctx := map[string]interface{}{
			"timestamp_span_ms": spanMs,
			"timestamp_span_s":  spanMs / 1000,
			"sample_count":      len(buf),
			"min_timestamp":     minTs,
			"max_timestamp":     maxTs,
		}
		evt := e.createAlert(
			bizKey,
			model.AlertTypeTimeDistribution,
			model.AlertSeverityCritical,
			fmt.Sprintf("时间分布异常: 业务[%s] 连续%d个ID的时间戳跨度=%dms超过10秒阈值", bizKey, len(buf), spanMs),
			ctx,
		)
		e.storeAndPublishAlert(evt)
	}

	e.idBufferMu.Lock()
	e.idBuffer[bizKey] = nil
	e.idBufferMu.Unlock()
}

func (e *AnalysisEngine) detectSpikes(keys []*model.BusinessKey, minuteBucket int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	for _, bk := range keys {
		redisKey := fmt.Sprintf("%s%s:%d", analysisRatePrefix, bk.BusinessKey, minuteBucket)
		currentVal, err := rediscli.Client.Get(ctx, redisKey).Int64()
		if err != nil || currentVal == 0 {
			continue
		}

		var sum int64
		var count int64
		for i := 1; i <= 10; i++ {
			pastBucket := minuteBucket - int64(i)*60000
			pastKey := fmt.Sprintf("%s%s:%d", analysisRatePrefix, bk.BusinessKey, pastBucket)
			val, err := rediscli.Client.Get(ctx, pastKey).Int64()
			if err == nil {
				sum += val
				count++
			}
		}

		if count < 3 {
			continue
		}

		avg := sum / count
		if avg <= 0 {
			continue
		}

		if currentVal > avg*5 {
			ctxMap := map[string]interface{}{
				"current_count": currentVal,
				"past_avg":      avg,
				"past_minutes":  count,
				"ratio":         float64(currentVal) / float64(avg),
			}
			severity := model.AlertSeverityWarning
			if currentVal > avg*10 {
				severity = model.AlertSeverityCritical
			}
			evt := e.createAlert(
				bk.BusinessKey,
				model.AlertTypeSpike,
				severity,
				fmt.Sprintf("突增检测: 业务[%s] 当前分钟生成量=%d 超过过去10分钟均值=%d的5倍(实际%.2f倍)", bk.BusinessKey, currentVal, avg, float64(currentVal)/float64(avg)),
				ctxMap,
			)
			e.storeAndPublishAlert(evt)
		}
	}
}

func (e *AnalysisEngine) detectQuotaWarnings(keys []*model.BusinessKey) {
	now := time.Now()
	if now.Hour() >= 18 {
		return
	}

	qm := quota.GetManager()
	if qm == nil {
		return
	}

	for _, bk := range keys {
		if bk.DailyQuota <= 0 {
			continue
		}
		used, err := qm.GetUsage(bk.BusinessKey)
		if err != nil {
			continue
		}
		pct := float64(used) / float64(bk.DailyQuota) * 100
		if pct >= 80 {
			ctxMap := map[string]interface{}{
				"daily_quota": bk.DailyQuota,
				"used":        used,
				"percentage":  pct,
				"remaining":   bk.DailyQuota - used,
				"current_hour": now.Hour(),
			}
			severity := model.AlertSeverityWarning
			if pct >= 95 {
				severity = model.AlertSeverityCritical
			}
			evt := e.createAlert(
				bk.BusinessKey,
				model.AlertTypeQuotaWarning,
				severity,
				fmt.Sprintf("配额耗尽预警: 业务[%s] 日配额使用率=%.2f%% 超过80%% 且当前时间未过18:00", bk.BusinessKey, pct),
				ctxMap,
			)
			e.storeAndPublishAlert(evt)
		}
	}
}

func (e *AnalysisEngine) createAlert(bizKey string, alertType model.AlertType, severity model.AlertSeverity, message string, ctxMap map[string]interface{}) *model.AlertEvent {
	ctxJSON, _ := json.Marshal(ctxMap)
	return &model.AlertEvent{
		BusinessKey:  bizKey,
		AlertType:    alertType,
		Severity:     severity,
		Message:      message,
		ContextJSON:  ctxJSON,
		CreatedAt:    time.Now(),
		Acknowledged: false,
	}
}

func (e *AnalysisEngine) storeAndPublishAlert(evt *model.AlertEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := db.Pool.QueryRow(ctx,
		`INSERT INTO alert_events (business_key, alert_type, severity, message, context_json, created_at, acknowledged)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		evt.BusinessKey, evt.AlertType, evt.Severity, evt.Message, evt.ContextJSON, evt.CreatedAt, false,
	).Scan(&evt.ID)
	if err != nil {
		log.Printf("[Analysis] store alert failed: %v", err)
		return
	}

	alertJSON, _ := json.Marshal(evt)
	rediscli.Client.Publish(ctx, alertPubSubChannel, string(alertJSON))

	e.mu.Lock()
	for ch := range e.alertSubs {
		select {
		case ch <- evt:
		default:
		}
	}
	e.mu.Unlock()

	log.Printf("[Analysis][ALERT][%s] %s: %s", evt.Severity, evt.BusinessKey, evt.Message)
}

func (e *AnalysisEngine) subscribeRedisAlerts() {
	ctx := e.ctx
	sub := rediscli.Client.Subscribe(ctx, alertPubSubChannel)
	defer sub.Close()

	ch := sub.Channel()
	for e.running {
		select {
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var evt model.AlertEvent
			if err := json.Unmarshal([]byte(msg.Payload), &evt); err == nil {
				e.mu.Lock()
				for subCh := range e.alertSubs {
					select {
					case subCh <- &evt:
					default:
					}
				}
				e.mu.Unlock()
			}
		case <-ctx.Done():
			return
		}
	}
}

func (e *AnalysisEngine) SubscribeAlerts() chan *model.AlertEvent {
	ch := make(chan *model.AlertEvent, 100)
	e.mu.Lock()
	e.alertSubs[ch] = struct{}{}
	e.mu.Unlock()
	return ch
}

func (e *AnalysisEngine) UnsubscribeAlerts(ch chan *model.AlertEvent) {
	e.mu.Lock()
	delete(e.alertSubs, ch)
	e.mu.Unlock()
	close(ch)
}

func GetAlertChannel() string {
	return alertPubSubChannel
}

func ListAlerts24h() ([]*model.AlertEvent, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := db.Pool.Query(ctx,
		`SELECT id, business_key, alert_type, severity, message, context_json, created_at, acknowledged, acknowledged_at, acknowledged_by
		 FROM alert_events
		 WHERE created_at >= NOW() - INTERVAL '24 hours'
		 ORDER BY created_at DESC
		 LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]*model.AlertEvent, 0)
	for rows.Next() {
		evt := &model.AlertEvent{}
		err := rows.Scan(&evt.ID, &evt.BusinessKey, &evt.AlertType, &evt.Severity,
			&evt.Message, &evt.ContextJSON, &evt.CreatedAt, &evt.Acknowledged,
			&evt.AcknowledgedAt, &evt.AcknowledgedBy)
		if err != nil {
			continue
		}
		results = append(results, evt)
	}
	return results, nil
}

func GetAlertStats24h() (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var warningCount, criticalCount, totalCount, unackCount int64
	err := db.Pool.QueryRow(ctx,
		`SELECT 
		 	COUNT(*) as total,
		 	COUNT(CASE WHEN severity='warning' THEN 1 END) as warning,
		 	COUNT(CASE WHEN severity='critical' THEN 1 END) as critical,
		 	COUNT(CASE WHEN acknowledged=false THEN 1 END) as unack
		 FROM alert_events WHERE created_at >= NOW() - INTERVAL '24 hours'`).Scan(
		&totalCount, &warningCount, &criticalCount, &unackCount)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"total":     totalCount,
		"warning":   warningCount,
		"critical":  criticalCount,
		"unacknowledged": unackCount,
	}, nil
}

func AcknowledgeAlert(id int64, operator string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	ct, err := db.Pool.Exec(ctx,
		`UPDATE alert_events SET acknowledged=true, acknowledged_at=NOW(), acknowledged_by=$1 WHERE id=$2`,
		operator, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("alert event not found: id=%d", id)
	}
	return nil
}

func GetRateData24h(bizKey string) ([]map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := utils.CurrentTimestampMillis()
	endBucket := (now / 60000) * 60000
	startBucket := endBucket - 1439*60000

	keys := make([]string, 0, 1440)
	timestamps := make([]int64, 0, 1440)
	for ts := startBucket; ts <= endBucket; ts += 60000 {
		keys = append(keys, fmt.Sprintf("%s%s:%d", analysisRatePrefix, bizKey, ts))
		timestamps = append(timestamps, ts)
	}

	vals, err := rediscli.Client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}

	result := make([]map[string]interface{}, 0, len(vals))
	for i, v := range vals {
		count := int64(0)
		if v != nil {
			if s, ok := v.(string); ok {
				fmt.Sscanf(s, "%d", &count)
			}
		}
		result = append(result, map[string]interface{}{
			"timestamp": timestamps[i],
			"datetime":  time.UnixMilli(timestamps[i]).Format("2006-01-02 15:04:05"),
			"count":     count,
		})
	}
	return result, nil
}

func GetSegmentHealthData() ([]*model.SegmentHealthData, error) {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := utils.CurrentTimestampMillis()
	hourBucket := (now / 3600000) * 3600000

	qm := quota.GetManager()
	rcm := recycle.GetManager()
	segMgr := segment.GetManager()

	result := make([]*model.SegmentHealthData, 0)
	for _, bk := range keys {
		if bk.StrategyType != model.StrategySegment {
			continue
		}

		remainingPct := 0.0
		if segMgr != nil {
			status := segMgr.GetBufferStatus(bk.BusinessKey)
			if status != nil {
				remaining, _ := status["current_remaining"].(int64)
				if bk.SegmentStep > 0 {
					remainingPct = float64(remaining) / float64(bk.SegmentStep) * 100
				}
			}
		}

		recycleSize := int64(0)
		if rcm != nil {
			recycleSize, _ = rcm.GetPoolSize(bk.BusinessKey)
		}

		quotaUsage := 0.0
		if qm != nil && bk.DailyQuota > 0 {
			used, _ := qm.GetUsage(bk.BusinessKey)
			quotaUsage = float64(used) / float64(bk.DailyQuota) * 100
		}

		skipKey := fmt.Sprintf("%s%s:%d", analysisSkipPrefix, bk.BusinessKey, hourBucket)
		skipCount, _ := rediscli.Client.Get(ctx, skipKey).Int64()

		result = append(result, &model.SegmentHealthData{
			BusinessKey:         bk.BusinessKey,
			RemainingPercentage: remainingPct,
			RecyclePoolSize:     recycleSize,
			QuotaUsage:          quotaUsage,
			SkipCount1h:         skipCount,
		})
	}

	return result, nil
}

func ListUnacknowledgedAlerts() ([]*model.AlertEvent, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := db.Pool.Query(ctx,
		`SELECT id, business_key, alert_type, severity, message, context_json, created_at, acknowledged, acknowledged_at, acknowledged_by
		 FROM alert_events
		 WHERE acknowledged = false
		 ORDER BY created_at DESC
		 LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]*model.AlertEvent, 0)
	for rows.Next() {
		evt := &model.AlertEvent{}
		err := rows.Scan(&evt.ID, &evt.BusinessKey, &evt.AlertType, &evt.Severity,
			&evt.Message, &evt.ContextJSON, &evt.CreatedAt, &evt.Acknowledged,
			&evt.AcknowledgedAt, &evt.AcknowledgedBy)
		if err != nil {
			continue
		}
		results = append(results, evt)
	}
	return results, nil
}

func init() {
	_ = pgx.ErrNoRows
}
