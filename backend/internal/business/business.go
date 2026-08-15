package business

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/idgen/id-gen-service/internal/db"
	"github.com/idgen/id-gen-service/internal/model"
	"github.com/idgen/id-gen-service/internal/segment"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
	"github.com/idgen/id-gen-service/pkg/utils"
)

func GetBusinessKey(key string) (*model.BusinessKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	bk := &model.BusinessKey{}
	err := db.Pool.QueryRow(ctx,
		`SELECT id, business_key, strategy_type, segment_step, max_id, 
		        daily_estimate, daily_quota, rps_limit, description, enabled, created_at, updated_at 
		 FROM business_keys WHERE business_key=$1`, key).Scan(
		&bk.ID, &bk.BusinessKey, &bk.StrategyType, &bk.SegmentStep, &bk.MaxID,
		&bk.DailyEstimate, &bk.DailyQuota, &bk.RPSLimit, &bk.Description, &bk.Enabled, &bk.CreatedAt, &bk.UpdatedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, customerr.ErrBusinessKeyNotFound
		}
		return nil, err
	}
	return bk, nil
}

func ValidateKeyForGenerate(key string) (*model.BusinessKey, error) {
	bk, err := GetBusinessKey(key)
	if err != nil {
		return nil, err
	}
	if !bk.Enabled {
		return nil, customerr.ErrBusinessKeyDisabled
	}
	return bk, nil
}

func ListBusinessKeys() ([]*model.BusinessKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := db.Pool.Query(ctx,
		`SELECT id, business_key, strategy_type, segment_step, max_id, 
		        daily_estimate, daily_quota, rps_limit, description, enabled, created_at, updated_at 
		 FROM business_keys WHERE business_key != '_admin_internal' ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*model.BusinessKey
	for rows.Next() {
		bk := &model.BusinessKey{}
		err := rows.Scan(
			&bk.ID, &bk.BusinessKey, &bk.StrategyType, &bk.SegmentStep, &bk.MaxID,
			&bk.DailyEstimate, &bk.DailyQuota, &bk.RPSLimit, &bk.Description, &bk.Enabled, &bk.CreatedAt, &bk.UpdatedAt)
		if err != nil {
			continue
		}
		list = append(list, bk)
	}
	return list, nil
}

type CreateKeyParams struct {
	BusinessKey   string            `json:"business_key"`
	StrategyType  model.StrategyType `json:"strategy_type"`
	SegmentStep   int64             `json:"segment_step"`
	DailyEstimate int64             `json:"daily_estimate"`
	DailyQuota    int64             `json:"daily_quota"`
	RPSLimit      int64             `json:"rps_limit"`
	Description   string            `json:"description"`
}

func CreateKey(p CreateKeyParams) (*model.BusinessKey, error) {
	if p.BusinessKey == "" || p.BusinessKey == "_admin_internal" {
		return nil, customerr.ErrInvalidParam
	}
	if p.StrategyType != model.StrategySnowflake && p.StrategyType != model.StrategySegment {
		return nil, customerr.ErrInvalidParam
	}
	if p.SegmentStep <= 0 {
		p.SegmentStep = 1000
	}
	if p.DailyQuota < 0 {
		p.DailyQuota = 0
	}
	if p.RPSLimit < 0 {
		p.RPSLimit = 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	bk := &model.BusinessKey{}
	err := db.Pool.QueryRow(ctx,
		`INSERT INTO business_keys (business_key, strategy_type, segment_step, max_id, daily_estimate, daily_quota, rps_limit, description)
		 VALUES ($1, $2, $3, 0, $4, $5, $6, $7)
		 RETURNING id, business_key, strategy_type, segment_step, max_id, 
		           daily_estimate, daily_quota, rps_limit, description, enabled, created_at, updated_at`,
		p.BusinessKey, p.StrategyType, p.SegmentStep, p.DailyEstimate, p.DailyQuota, p.RPSLimit, p.Description).Scan(
		&bk.ID, &bk.BusinessKey, &bk.StrategyType, &bk.SegmentStep, &bk.MaxID,
		&bk.DailyEstimate, &bk.DailyQuota, &bk.RPSLimit, &bk.Description, &bk.Enabled, &bk.CreatedAt, &bk.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return bk, nil
}

type UpdateKeyParams struct {
	StrategyType  *model.StrategyType `json:"strategy_type"`
	SegmentStep   *int64              `json:"segment_step"`
	DailyEstimate *int64              `json:"daily_estimate"`
	DailyQuota    *int64              `json:"daily_quota"`
	RPSLimit      *int64              `json:"rps_limit"`
	Description   *string             `json:"description"`
	Enabled       *bool               `json:"enabled"`
}

func UpdateKey(key string, p UpdateKeyParams) (*model.BusinessKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := db.ExecTx(ctx, func(tx pgx.Tx) error {
		changes := []string{"updated_at = NOW()"}
		args := []interface{}{}
		argIdx := 1

		if p.StrategyType != nil {
			if *p.StrategyType != model.StrategySnowflake && *p.StrategyType != model.StrategySegment {
				return customerr.ErrInvalidParam
			}
			changes = append(changes, "strategy_type = $"+itoa(argIdx))
			args = append(args, *p.StrategyType)
			argIdx++
		}
		if p.SegmentStep != nil {
			if *p.SegmentStep <= 0 {
				return customerr.ErrInvalidParam
			}
			changes = append(changes, "segment_step = $"+itoa(argIdx))
			args = append(args, *p.SegmentStep)
			argIdx++
		}
		if p.DailyEstimate != nil {
			changes = append(changes, "daily_estimate = $"+itoa(argIdx))
			args = append(args, *p.DailyEstimate)
			argIdx++
		}
		if p.DailyQuota != nil {
			if *p.DailyQuota < 0 {
				return customerr.ErrInvalidParam
			}
			changes = append(changes, "daily_quota = $"+itoa(argIdx))
			args = append(args, *p.DailyQuota)
			argIdx++
		}
		if p.RPSLimit != nil {
			if *p.RPSLimit < 0 {
				return customerr.ErrInvalidParam
			}
			changes = append(changes, "rps_limit = $"+itoa(argIdx))
			args = append(args, *p.RPSLimit)
			argIdx++
		}
		if p.Description != nil {
			changes = append(changes, "description = $"+itoa(argIdx))
			args = append(args, *p.Description)
			argIdx++
		}
		if p.Enabled != nil {
			changes = append(changes, "enabled = $"+itoa(argIdx))
			args = append(args, *p.Enabled)
			argIdx++
		}

		if len(changes) <= 1 {
			return nil
		}

		args = append(args, key)
		query := `UPDATE business_keys SET ` + joinChanges(changes) + ` WHERE business_key = $` + itoa(argIdx)
		ct, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return customerr.ErrBusinessKeyNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if p.SegmentStep != nil || p.StrategyType != nil {
		if mgr := segment.GetManager(); mgr != nil {
			mgr.ResetBuffer(key)
		}
	}

	return GetBusinessKey(key)
}

func DisableKey(key string) error {
	enabled := false
	_, err := UpdateKey(key, UpdateKeyParams{Enabled: &enabled})
	return err
}

func EnableKey(key string) error {
	enabled := true
	_, err := UpdateKey(key, UpdateKeyParams{Enabled: &enabled})
	return err
}

type CreateTokenParams struct {
	TokenName string     `json:"token_name"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedBy string     `json:"created_by"`
}

func CreateToken(bizKey string, p CreateTokenParams) (*model.ApiToken, error) {
	if p.TokenName == "" {
		return nil, customerr.ErrInvalidParam
	}
	if p.CreatedBy == "" {
		p.CreatedBy = "system"
	}

	tokenStr, err := utils.GenerateToken()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	tok := &model.ApiToken{}
	err = db.Pool.QueryRow(ctx,
		`INSERT INTO api_tokens (business_key, token, token_name, expires_at, created_by)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, business_key, token, token_name, expires_at, revoked, created_by, created_at`,
		bizKey, tokenStr, p.TokenName, p.ExpiresAt, p.CreatedBy).Scan(
		&tok.ID, &tok.BusinessKey, &tok.Token, &tok.TokenName, &tok.ExpiresAt,
		&tok.Revoked, &tok.CreatedBy, &tok.CreatedAt)
	if err != nil {
		return nil, err
	}
	return tok, nil
}

func ListTokens(bizKey string) ([]*model.ApiToken, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	rows, err := db.Pool.Query(ctx,
		`SELECT id, business_key, token, token_name, expires_at, revoked, created_by, created_at, revoked_at
		 FROM api_tokens WHERE business_key=$1 ORDER BY created_at DESC`, bizKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*model.ApiToken
	for rows.Next() {
		tok := &model.ApiToken{}
		err := rows.Scan(&tok.ID, &tok.BusinessKey, &tok.Token, &tok.TokenName,
			&tok.ExpiresAt, &tok.Revoked, &tok.CreatedBy, &tok.CreatedAt, &tok.RevokedAt)
		if err != nil {
			continue
		}
		list = append(list, tok)
	}
	return list, nil
}

func RevokeToken(tokenStr string, operator string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	ct, err := db.Pool.Exec(ctx,
		`UPDATE api_tokens SET revoked=TRUE, revoked_at=NOW() WHERE token=$1 AND revoked=FALSE`,
		tokenStr)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return customerr.ErrTokenInvalid
	}
	return nil
}

func ValidateToken(tokenStr string) (bizKey string, err error) {
	if tokenStr == "" {
		return "", customerr.ErrTokenInvalid
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var (
		bk       string
		revoked  bool
		expiresAt *time.Time
	)
	err = db.Pool.QueryRow(ctx,
		`SELECT business_key, revoked, expires_at FROM api_tokens WHERE token=$1`,
		tokenStr).Scan(&bk, &revoked, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", customerr.ErrTokenInvalid
		}
		return "", err
	}
	if revoked {
		return "", customerr.ErrTokenRevoked
	}
	if expiresAt != nil && expiresAt.Before(time.Now()) {
		return "", customerr.ErrTokenExpired
	}
	return bk, nil
}

func itoa(i int) string {
	return strconv.Itoa(i)
}

func joinChanges(changes []string) string {
	return strings.Join(changes, ", ")
}
