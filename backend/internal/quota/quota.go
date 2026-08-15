package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	rediscli "github.com/idgen/id-gen-service/internal/redis"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
)

const (
	dailyQuotaPrefix = "idgen:quota:daily:"
)

type QuotaManager struct{}

var (
	manager *QuotaManager
)

func Init() {
	manager = &QuotaManager{}
}

func GetManager() *QuotaManager {
	return manager
}

func getTodayKey(bizKey string) string {
	now := time.Now()
	dateStr := now.Format("2006-01-02")
	return fmt.Sprintf("%s%s:%s", dailyQuotaPrefix, bizKey, dateStr)
}

func secondsUntilTomorrow() int64 {
	now := time.Now()
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	return int64(tomorrow.Sub(now).Seconds())
}

func (qm *QuotaManager) CheckAndConsume(bizKey string, dailyQuota int64, count int64) (remaining int64, retryAfter int64, err error) {
	if dailyQuota <= 0 {
		return 0, 0, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := getTodayKey(bizKey)

	pipe := rediscli.Client.TxPipeline()
	incr := pipe.IncrBy(ctx, key, count)
	pipe.Expire(ctx, key, time.Duration(secondsUntilTomorrow()+60)*time.Second)
	_, err = pipe.Exec(ctx)
	if err != nil {
		return 0, 0, err
	}

	current := incr.Val()
	if current > dailyQuota {
		rediscli.Client.DecrBy(ctx, key, count)
		return dailyQuota - (current - count), secondsUntilTomorrow(), customerr.ErrQuotaExceeded
	}

	return dailyQuota - current, 0, nil
}

func (qm *QuotaManager) GetUsage(bizKey string) (used int64, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := getTodayKey(bizKey)
	val, err := rediscli.Client.Get(ctx, key).Int64()
	if err != nil {
		if err == redis.Nil {
			return 0, nil
		}
		return 0, err
	}
	return val, nil
}

func (qm *QuotaManager) GetRetryAfter() int64 {
	return secondsUntilTomorrow()
}
