package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	rediscli "github.com/idgen/id-gen-service/internal/redis"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
)

const (
	rateLimitPrefix = "idgen:ratelimit:"
	bucketCount     = 10
	bucketMs        = 100
	windowMs        = 1000
)

type RateLimiter struct{}

var (
	limiter *RateLimiter
)

func Init() {
	limiter = &RateLimiter{}
}

func GetLimiter() *RateLimiter {
	return limiter
}

func bucketKey(bizKey string, bucketTs int64) string {
	return fmt.Sprintf("%s%s:%d", rateLimitPrefix, bizKey, bucketTs)
}

func alignBucket(tsMs int64) int64 {
	return tsMs / windowMs * windowMs
}

func (rl *RateLimiter) CheckAndConsume(bizKey string, rpsLimit int64) (remaining int64, retryAfterMs int64, err error) {
	if rpsLimit <= 0 {
		return 0, 0, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	now := time.Now().UnixMilli()
	curBucket := alignBucket(now)
	windowStartBucket := alignBucket(now - windowMs + 1)

	pipe := rediscli.Client.Pipeline()

	var bucketTimestamps []int64
	getCmds := make(map[int64]*redis.StringCmd)
	for i := 0; i < bucketCount; i++ {
		bucketTs := curBucket - int64(i)*bucketMs
		if bucketTs < windowStartBucket {
			break
		}
		bucketTimestamps = append(bucketTimestamps, bucketTs)
		key := bucketKey(bizKey, bucketTs)
		getCmds[bucketTs] = pipe.Get(ctx, key)
	}

	curKey := bucketKey(bizKey, curBucket)
	incrCmd := pipe.Incr(ctx, curKey)
	pipe.Expire(ctx, curKey, 3*time.Second)

	_, _ = pipe.Exec(ctx)

	var totalInWindow int64
	var oldestNonEmptyBucket int64 = -1
	for _, bucketTs := range bucketTimestamps {
		cmd := getCmds[bucketTs]
		if cmd == nil {
			continue
		}
		val, err := cmd.Int64()
		if err == nil {
			totalInWindow += val
			if oldestNonEmptyBucket == -1 || bucketTs < oldestNonEmptyBucket {
				oldestNonEmptyBucket = bucketTs
			}
		}
	}

	var newTotal int64
	if incrCmd.Err() == nil {
		newTotal = totalInWindow + 1
	} else {
		newTotal = totalInWindow
	}

	if newTotal > rpsLimit {
		rediscli.Client.Decr(ctx, curKey)

		var waitMs int64
		if oldestNonEmptyBucket >= 0 {
			waitMs = oldestNonEmptyBucket + windowMs - now
		} else {
			waitMs = curBucket + bucketMs - now
		}
		if waitMs <= 0 {
			waitMs = 10
		}
		if waitMs > windowMs {
			waitMs = windowMs
		}

		rem := rpsLimit - totalInWindow
		if rem < 0 {
			rem = 0
		}

		return rem, waitMs, customerr.ErrRateLimited
	}

	remaining = rpsLimit - newTotal
	if remaining < 0 {
		remaining = 0
	}

	return remaining, 0, nil
}
