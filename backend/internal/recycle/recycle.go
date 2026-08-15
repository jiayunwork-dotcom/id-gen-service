package recycle

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	rediscli "github.com/idgen/id-gen-service/internal/redis"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
)

const (
	recyclePoolPrefix = "idgen:recycle:"
)

type RecycleManager struct{}

var (
	manager *RecycleManager
)

func Init() {
	manager = &RecycleManager{}
}

func GetManager() *RecycleManager {
	return manager
}

func poolKey(bizKey string) string {
	return fmt.Sprintf("%s%s", recyclePoolPrefix, bizKey)
}

func (rm *RecycleManager) RecycleIDs(bizKey string, ids []int64, maxAllocatedID int64) error {
	if len(ids) == 0 {
		return customerr.ErrInvalidParam
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	key := poolKey(bizKey)

	pipe := rediscli.Client.Pipeline()
	for _, id := range ids {
		if id <= 0 || id > maxAllocatedID {
			return customerr.ErrRecycleInvalidID
		}
		pipe.ZAdd(ctx, key, redis.Z{Score: float64(id), Member: id})
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return err
	}

	return nil
}

func (rm *RecycleManager) PopIDs(bizKey string, count int) ([]int64, error) {
	if count <= 0 {
		return nil, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := poolKey(bizKey)

	result, err := rediscli.Client.ZPopMin(ctx, key, int64(count)).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, err
	}

	ids := make([]int64, 0, len(result))
	for _, z := range result {
		switch v := z.Member.(type) {
		case string:
			if id, parseErr := strconv.ParseInt(v, 10, 64); parseErr == nil {
				ids = append(ids, id)
			}
		case float64:
			ids = append(ids, int64(v))
		case int64:
			ids = append(ids, v)
		}
	}

	return ids, nil
}

func (rm *RecycleManager) GetPoolSize(bizKey string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := poolKey(bizKey)
	return rediscli.Client.ZCard(ctx, key).Result()
}

func (rm *RecycleManager) ClearPool(bizKey string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := poolKey(bizKey)
	return rediscli.Client.Del(ctx, key).Err()
}

func (rm *RecycleManager) ListAllPools(bizKeys []string) (map[string]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result := make(map[string]int64)
	pipe := rediscli.Client.Pipeline()
	cmds := make(map[string]*redis.IntCmd)
	for _, k := range bizKeys {
		key := poolKey(k)
		cmds[k] = pipe.ZCard(ctx, key)
	}
	_, _ = pipe.Exec(ctx)

	for k, cmd := range cmds {
		val, err := cmd.Result()
		if err == nil {
			result[k] = val
		} else {
			result[k] = 0
		}
	}

	return result, nil
}

func (rm *RecycleManager) CheckDuplicate(bizKey string, id int64) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := poolKey(bizKey)
	score, err := rediscli.Client.ZScore(ctx, key, fmt.Sprintf("%d", id)).Result()
	if err != nil {
		if err == redis.Nil {
			return false, nil
		}
		return false, err
	}
	return score == float64(id), nil
}
