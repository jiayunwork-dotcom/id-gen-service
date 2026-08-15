package model

import "time"

type StrategyType string

const (
	StrategySnowflake StrategyType = "snowflake"
	StrategySegment   StrategyType = "segment"
)

type BusinessKey struct {
	ID            int64        `db:"id" json:"id"`
	BusinessKey   string       `db:"business_key" json:"business_key"`
	StrategyType  StrategyType `db:"strategy_type" json:"strategy_type"`
	SegmentStep   int64        `db:"segment_step" json:"segment_step"`
	MaxID         int64        `db:"max_id" json:"max_id"`
	DailyEstimate int64        `db:"daily_estimate" json:"daily_estimate"`
	DailyQuota    int64        `db:"daily_quota" json:"daily_quota"`
	RPSLimit      int64        `db:"rps_limit" json:"rps_limit"`
	Description   string       `db:"description" json:"description"`
	Enabled       bool         `db:"enabled" json:"enabled"`
	CreatedAt     time.Time    `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time    `db:"updated_at" json:"updated_at"`
}

type WorkerNode struct {
	WorkerID     int       `db:"worker_id" json:"worker_id"`
	NodeIP       string    `db:"node_ip" json:"node_ip"`
	HeartbeatAt  time.Time `db:"heartbeat_at" json:"heartbeat_at"`
	RegisteredAt time.Time `db:"registered_at" json:"registered_at"`
	Status       string    `db:"status" json:"status"`
}

type ApiToken struct {
	ID           int64      `db:"id" json:"id"`
	BusinessKey  string     `db:"business_key" json:"business_key"`
	Token        string     `db:"token" json:"token"`
	TokenName    string     `db:"token_name" json:"token_name"`
	ExpiresAt    *time.Time `db:"expires_at" json:"expires_at"`
	Revoked      bool       `db:"revoked" json:"revoked"`
	CreatedBy    string     `db:"created_by" json:"created_by"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	RevokedAt    *time.Time `db:"revoked_at" json:"revoked_at"`
}

type AuditLog struct {
	ID            int64     `db:"id" json:"id"`
	Operator      string    `db:"operator" json:"operator"`
	Action        string    `db:"action" json:"action"`
	TargetType    string    `db:"target_type" json:"target_type"`
	TargetKey     string    `db:"target_key" json:"target_key"`
	OldValue      []byte    `db:"old_value" json:"old_value"`
	NewValue      []byte    `db:"new_value" json:"new_value"`
	ChangeSummary string    `db:"change_summary" json:"change_summary"`
	CreatedAt     time.Time `db:"created_at" json:"created_at"`
}

type SnowflakeDecode struct {
	Timestamp  int64 `json:"timestamp"`
	WorkerID   int64 `json:"worker_id"`
	Sequence   int64 `json:"sequence"`
	DateTime   string `json:"datetime"`
}

type IDResponse struct {
	ID int64 `json:"id"`
}

type BatchIDResponse struct {
	IDs []int64 `json:"ids"`
}

type MonitorData struct {
	Timestamp        int64             `json:"timestamp"`
	BusinessQPS      map[string]int64  `json:"business_qps"`
	NodeSegmentUsage map[string]int64  `json:"node_segment_usage"`
	BufferSwitches   map[string]int64  `json:"buffer_switches"`
	ClockRollbacks   int64             `json:"clock_rollbacks"`
	Alerts           []string          `json:"alerts"`
}

type AlertSeverity string

const (
	AlertSeverityWarning  AlertSeverity = "warning"
	AlertSeverityCritical AlertSeverity = "critical"
)

type AlertType string

const (
	AlertTypeSpike          AlertType = "spike"
	AlertTypeSkipNumber     AlertType = "skip_number"
	AlertTypeTimeDistribution AlertType = "time_distribution"
	AlertTypeQuotaWarning   AlertType = "quota_warning"
)

type AlertEvent struct {
	ID             int64        `db:"id" json:"id"`
	BusinessKey    string       `db:"business_key" json:"business_key"`
	AlertType      AlertType    `db:"alert_type" json:"alert_type"`
	Severity       AlertSeverity `db:"severity" json:"severity"`
	Message        string       `db:"message" json:"message"`
	ContextJSON    []byte       `db:"context_json" json:"context_json"`
	CreatedAt      time.Time    `db:"created_at" json:"created_at"`
	Acknowledged   bool         `db:"acknowledged" json:"acknowledged"`
	AcknowledgedAt *time.Time   `db:"acknowledged_at" json:"acknowledged_at"`
	AcknowledgedBy string       `db:"acknowledged_by" json:"acknowledged_by"`
}

type SegmentHealthData struct {
	BusinessKey         string  `json:"business_key"`
	RemainingPercentage float64 `json:"remaining_percentage"`
	RecyclePoolSize     int64   `json:"recycle_pool_size"`
	QuotaUsage          float64 `json:"quota_usage"`
	SkipCount1h         int64   `json:"skip_count_1h"`
}
