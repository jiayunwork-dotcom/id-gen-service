package audit

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/idgen/id-gen-service/internal/db"
	"github.com/idgen/id-gen-service/internal/model"
)

func Log(operator, action, targetType, targetKey string, oldValue, newValue interface{}, summary string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var oldJSON, newJSON []byte
	if oldValue != nil {
		oldJSON, _ = json.Marshal(oldValue)
	}
	if newValue != nil {
		newJSON, _ = json.Marshal(newValue)
	}

	_, _ = db.Pool.Exec(ctx,
		`INSERT INTO audit_logs (operator, action, target_type, target_key, old_value, new_value, change_summary)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		operator, action, targetType, targetKey, oldJSON, newJSON, summary)
}

func List(startTime, endTime *time.Time, targetType, targetKey, action string, limit, offset int) ([]*model.AuditLog, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	where := []string{"1=1"}
	args := []interface{}{}
	argIdx := 1

	if startTime != nil {
		where = append(where, "created_at >= $"+argIdxStr(argIdx))
		args = append(args, *startTime)
		argIdx++
	}
	if endTime != nil {
		where = append(where, "created_at <= $"+argIdxStr(argIdx))
		args = append(args, *endTime)
		argIdx++
	}
	if targetType != "" {
		where = append(where, "target_type = $"+argIdxStr(argIdx))
		args = append(args, targetType)
		argIdx++
	}
	if targetKey != "" {
		where = append(where, "target_key LIKE $"+argIdxStr(argIdx))
		args = append(args, "%"+targetKey+"%")
		argIdx++
	}
	if action != "" {
		where = append(where, "action = $"+argIdxStr(argIdx))
		args = append(args, action)
		argIdx++
	}

	whereClause := joinStr(where, " AND ")

	var total int64
	countQuery := "SELECT COUNT(*) FROM audit_logs WHERE " + whereClause
	err := db.Pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	listQuery := `SELECT id, operator, action, target_type, target_key, old_value, new_value, change_summary, created_at
		FROM audit_logs WHERE ` + whereClause + ` ORDER BY created_at DESC LIMIT $` + argIdxStr(argIdx) + ` OFFSET $` + argIdxStr(argIdx+1)
	args = append(args, limit, offset)

	rows, err := db.Pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []*model.AuditLog
	for rows.Next() {
		al := &model.AuditLog{}
		err := rows.Scan(&al.ID, &al.Operator, &al.Action, &al.TargetType, &al.TargetKey,
			&al.OldValue, &al.NewValue, &al.ChangeSummary, &al.CreatedAt)
		if err != nil {
			continue
		}
		list = append(list, al)
	}
	return list, total, nil
}

func argIdxStr(i int) string {
	return strconv.Itoa(i)
}

func joinStr(arr []string, sep string) string {
	return strings.Join(arr, sep)
}
