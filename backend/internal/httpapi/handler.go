package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"github.com/idgen/id-gen-service/internal/analysis"
	"github.com/idgen/id-gen-service/internal/audit"
	"github.com/idgen/id-gen-service/internal/business"
	"github.com/idgen/id-gen-service/internal/middleware"
	"github.com/idgen/id-gen-service/internal/model"
	"github.com/idgen/id-gen-service/internal/monitor"
	"github.com/idgen/id-gen-service/internal/quota"
	"github.com/idgen/id-gen-service/internal/ratelimit"
	"github.com/idgen/id-gen-service/internal/recycle"
	"github.com/idgen/id-gen-service/internal/segment"
	"github.com/idgen/id-gen-service/internal/snowflake"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
	"github.com/idgen/id-gen-service/pkg/utils"
)

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    data,
	})
}

func writeErr(w http.ResponseWriter, status int, err error) {
	if appErr, ok := err.(*customerr.AppError); ok {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"code":    appErr.Code,
			"message": appErr.Message,
		})
		return
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"code":    customerr.CodeInternalError,
		"message": err.Error(),
	})
}

func writeErrWithData(w http.ResponseWriter, status int, err error, data map[string]interface{}) {
	if appErr, ok := err.(*customerr.AppError); ok {
		w.WriteHeader(status)
		resp := map[string]interface{}{
			"success": false,
			"code":    appErr.Code,
			"message": appErr.Message,
		}
		for k, v := range data {
			resp[k] = v
		}
		json.NewEncoder(w).Encode(resp)
		return
	}
	w.WriteHeader(status)
	resp := map[string]interface{}{
		"success": false,
		"code":    customerr.CodeInternalError,
		"message": err.Error(),
	}
	for k, v := range data {
		resp[k] = v
	}
	json.NewEncoder(w).Encode(resp)
}

func getOperator(r *http.Request) string {
	return r.Header.Get("X-Operator")
}

func NewRouter(staticDir string) *mux.Router {
	r := mux.NewRouter()

	r.Use(middleware.CORSMiddleware)
	r.Use(middleware.JSONMiddleware)
	r.Use(middleware.QPSMonitorMiddleware)

	api := r.PathPrefix("/api/v1").Subrouter()
	api.Use(middleware.AuthMiddleware)

	api.HandleFunc("/id/{bizKey}", GenerateIDHandler).Methods("GET", "POST")
	api.HandleFunc("/batch/{bizKey}", GenerateBatchIDHandler).Methods("GET", "POST")
	api.HandleFunc("/decode/{id}", DecodeSnowflakeHandler).Methods("GET")
	api.HandleFunc("/recycle/{bizKey}", RecycleIDHandler).Methods("POST")

	admin := api.PathPrefix("/admin").Subrouter()
	admin.Use(middleware.AdminOnlyMiddleware)

	admin.HandleFunc("/business", ListBusinessKeysHandler).Methods("GET")
	admin.HandleFunc("/business", CreateBusinessKeyHandler).Methods("POST")
	admin.HandleFunc("/business/{key}", GetBusinessKeyHandler).Methods("GET")
	admin.HandleFunc("/business/{key}", UpdateBusinessKeyHandler).Methods("PUT")
	admin.HandleFunc("/business/{key}/disable", DisableBusinessKeyHandler).Methods("POST")
	admin.HandleFunc("/business/{key}/enable", EnableBusinessKeyHandler).Methods("POST")
	admin.HandleFunc("/business/{key}/tokens", ListTokensHandler).Methods("GET")
	admin.HandleFunc("/business/{key}/tokens", CreateTokenHandler).Methods("POST")
	admin.HandleFunc("/tokens/{token}/revoke", RevokeTokenHandler).Methods("POST")

	admin.HandleFunc("/nodes", ListNodesHandler).Methods("GET")
	admin.HandleFunc("/nodes/{id}/recycle", RecycleWorkerHandler).Methods("POST")

	admin.HandleFunc("/monitor/qps/{bizKey}", GetQPSHandler).Methods("GET")
	admin.HandleFunc("/monitor/qps-all", GetAllQPSHandler).Methods("GET")
	admin.HandleFunc("/monitor/segment-usage/{nodeIP}", GetSegmentUsageHandler).Methods("GET")
	admin.HandleFunc("/monitor/buffer-switches", GetBufferSwitchesHandler).Methods("GET")
	admin.HandleFunc("/monitor/clock-rollbacks", GetClockRollbacksHandler).Methods("GET")
	admin.HandleFunc("/monitor/alerts", GetAlertsHandler).Methods("GET")
	admin.HandleFunc("/monitor/buffer-status/{bizKey}", GetBufferStatusHandler).Methods("GET")
	admin.HandleFunc("/monitor/quota-usage", GetAllQuotaUsageHandler).Methods("GET")
	admin.HandleFunc("/monitor/quota-usage/{bizKey}", GetQuotaUsageHandler).Methods("GET")

	admin.HandleFunc("/recycle-pool", ListRecyclePoolsHandler).Methods("GET")
	admin.HandleFunc("/recycle-pool/{bizKey}", GetRecyclePoolHandler).Methods("GET")
	admin.HandleFunc("/recycle-pool/{bizKey}/clear", ClearRecyclePoolHandler).Methods("POST")

	admin.HandleFunc("/audit-logs", ListAuditLogsHandler).Methods("GET")

	admin.HandleFunc("/analysis/alerts", ListAlerts24hHandler).Methods("GET")
	admin.HandleFunc("/analysis/alerts/stats", GetAlertStatsHandler).Methods("GET")
	admin.HandleFunc("/analysis/alerts/unack", ListUnacknowledgedAlertsHandler).Methods("GET")
	admin.HandleFunc("/analysis/alerts/{id}/ack", AcknowledgeAlertHandler).Methods("POST")
	admin.HandleFunc("/analysis/rate/{bizKey}", GetRateData24hHandler).Methods("GET")
	admin.HandleFunc("/analysis/segment-health", GetSegmentHealthHandler).Methods("GET")
	admin.HandleFunc("/analysis/alerts/stream", AlertStreamHandler).Methods("GET")

	r.PathPrefix("/").Handler(spaFileServer(http.Dir(staticDir)))

	return r
}

func spaFileServer(root http.FileSystem) http.Handler {
	fs := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}

		f, err := root.Open(strings.TrimPrefix(r.URL.Path, "/"))
		if err != nil {
			indexFile, idxErr := root.Open("index.html")
			if idxErr != nil {
				http.NotFound(w, r)
				return
			}
			defer indexFile.Close()
			stat, _ := indexFile.Stat()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Length", fmt.Sprintf("%d", stat.Size()))
			http.ServeContent(w, r, "index.html", stat.ModTime(), indexFile)
			return
		}
		f.Close()

		fs.ServeHTTP(w, r)
	})
}

func GenerateIDHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]
	if bizKey == "" {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	tokenBizKey, _ := middleware.GetBizKeyFromCtx(r.Context())
	if tokenBizKey != "_admin_internal" && tokenBizKey != bizKey {
		writeErr(w, http.StatusForbidden, customerr.ErrForbidden)
		return
	}

	bk, err := business.ValidateKeyForGenerate(bizKey)
	if err != nil {
		if err == customerr.ErrBusinessKeyNotFound {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		if err == customerr.ErrBusinessKeyDisabled {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	if rl := ratelimit.GetLimiter(); rl != nil && bk.RPSLimit > 0 {
		remaining, retryMs, rlErr := rl.CheckAndConsume(bizKey, bk.RPSLimit)
		if rlErr != nil {
			w.Header().Set("Retry-After", strconv.FormatInt(retryMs, 10))
			w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
			writeErrWithData(w, http.StatusTooManyRequests, customerr.ErrRateLimited, map[string]interface{}{
				"retry_after_ms":            retryMs,
				"X-RateLimit-Remaining": remaining,
			})
			return
		}
		w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
	}

	if qm := quota.GetManager(); qm != nil && bk.DailyQuota > 0 {
		_, retrySec, qErr := qm.CheckAndConsume(bizKey, bk.DailyQuota, 1)
		if qErr != nil {
			w.Header().Set("Retry-After", strconv.FormatInt(retrySec, 10))
			writeErrWithData(w, http.StatusTooManyRequests, customerr.ErrQuotaExceeded, map[string]interface{}{
				"retry_after_seconds": retrySec,
			})
			return
		}
	}

	var id int64
	switch bk.StrategyType {
	case model.StrategySnowflake:
		id, err = snowflake.Get().NextID()
	case model.StrategySegment:
		id, err = segment.GetManager().NextID(bizKey)
		if mon := monitor.Get(); mon != nil {
			mon.RecordSegmentUsage(1)
		}
	default:
		writeErr(w, http.StatusInternalServerError, customerr.ErrInternalError)
		return
	}

	if err != nil {
		if appErr, ok := err.(*customerr.AppError); ok {
			switch appErr.Code {
			case customerr.CodeClockMovedBackwards, customerr.CodeClockWaitTimeout,
				customerr.CodeSeqOverflow, customerr.CodeSegmentExhausted, customerr.CodeSegmentPrefetchFail:
				if mon := monitor.Get(); mon != nil {
					if appErr.Code == customerr.CodeClockMovedBackwards || appErr.Code == customerr.CodeClockWaitTimeout {
						mon.RecordClockRollback(1)
					}
				}
				writeErr(w, http.StatusServiceUnavailable, err)
				return
			}
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	if a := analysis.Get(); a != nil {
		a.RecordGeneratedID(bizKey, id, bk.StrategyType)
	}

	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func GenerateBatchIDHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]
	if bizKey == "" {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	countStr := r.URL.Query().Get("count")
	if countStr == "" {
		countStr = r.FormValue("count")
	}
	startIDStr := r.URL.Query().Get("start_id")
	if startIDStr == "" {
		startIDStr = r.FormValue("start_id")
	}

	var count int
	var err error

	if countStr == "" {
		var body struct {
			Count   int   `json:"count"`
			StartID int64 `json:"start_id"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if body.Count <= 0 {
			body.Count = 1
		}
		count = body.Count
		if body.StartID > 0 {
			startIDStr = strconv.FormatInt(body.StartID, 10)
		}
	} else {
		count, err = strconv.Atoi(countStr)
		if err != nil || count <= 0 {
			writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
			return
		}
	}

	tokenBizKey, _ := middleware.GetBizKeyFromCtx(r.Context())
	if tokenBizKey != "_admin_internal" && tokenBizKey != bizKey {
		writeErr(w, http.StatusForbidden, customerr.ErrForbidden)
		return
	}

	bk, err := business.ValidateKeyForGenerate(bizKey)
	if err != nil {
		if err == customerr.ErrBusinessKeyNotFound || err == customerr.ErrBusinessKeyDisabled {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	if rl := ratelimit.GetLimiter(); rl != nil && bk.RPSLimit > 0 {
		remaining, retryMs, rlErr := rl.CheckAndConsume(bizKey, bk.RPSLimit)
		if rlErr != nil {
			w.Header().Set("Retry-After", strconv.FormatInt(retryMs, 10))
			w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
			writeErrWithData(w, http.StatusTooManyRequests, customerr.ErrRateLimited, map[string]interface{}{
				"retry_after_ms":            retryMs,
				"X-RateLimit-Remaining": remaining,
			})
			return
		}
		w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
	}

	if qm := quota.GetManager(); qm != nil && bk.DailyQuota > 0 {
		_, retrySec, qErr := qm.CheckAndConsume(bizKey, bk.DailyQuota, int64(count))
		if qErr != nil {
			w.Header().Set("Retry-After", strconv.FormatInt(retrySec, 10))
			writeErrWithData(w, http.StatusTooManyRequests, customerr.ErrQuotaExceeded, map[string]interface{}{
				"retry_after_seconds": retrySec,
			})
			return
		}
	}

	var ids []int64
	switch bk.StrategyType {
	case model.StrategySnowflake:
		ids, err = snowflake.Get().NextBatchID(count)
	case model.StrategySegment:
		if startIDStr != "" {
			startID, pErr := strconv.ParseInt(startIDStr, 10, 64)
			if pErr == nil && startID > 0 {
				var nearest int64
				ids, nearest, err = segment.GetManager().NextBatchIDWithStart(bizKey, startID, count)
				if err != nil {
					if appErr, ok := err.(*customerr.AppError); ok && appErr.Code == customerr.CodeStartIDUnavailable {
						writeErrWithData(w, http.StatusBadRequest, err, map[string]interface{}{
							"nearest_start_id": nearest,
						})
						return
					}
				}
			} else {
				ids, err = segment.GetManager().NextBatchID(bizKey, count)
			}
		} else {
			ids, err = segment.GetManager().NextBatchID(bizKey, count)
		}
		if err == nil {
			if m := monitor.Get(); m != nil {
				m.RecordSegmentUsage(int64(len(ids)))
			}
		}
	default:
		writeErr(w, http.StatusInternalServerError, customerr.ErrInternalError)
		return
	}

	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}

	if a := analysis.Get(); a != nil {
		for _, id := range ids {
			a.RecordGeneratedID(bizKey, id, bk.StrategyType)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"ids": ids, "count": len(ids)})
}

func DecodeSnowflakeHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	idStr := vars["id"]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidSnowflakeID)
		return
	}

	ts, workerID, seq := snowflake.DecodeID(id)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"timestamp": ts,
		"datetime":  utils.FromTimestampMillis(ts).Format("2006-01-02 15:04:05.000"),
		"worker_id": workerID,
		"sequence":  seq,
	})
}

func ListBusinessKeysHandler(w http.ResponseWriter, r *http.Request) {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func GetBusinessKeyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	key := vars["key"]
	bk, err := business.GetBusinessKey(key)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, bk)
}

func CreateBusinessKeyHandler(w http.ResponseWriter, r *http.Request) {
	var params business.CreateKeyParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	bk, err := business.CreateKey(params)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	audit.Log(operator, "create", "business_key", params.BusinessKey, nil, params, "创建业务Key")

	if mon := monitor.Get(); mon != nil {
		mon.SetDailyEstimate(params.BusinessKey, params.DailyEstimate)
	}

	writeJSON(w, http.StatusOK, bk)
}

func UpdateBusinessKeyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	key := vars["key"]

	oldBk, _ := business.GetBusinessKey(key)

	var params business.UpdateKeyParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	bk, err := business.UpdateKey(key, params)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	summary := "更新业务Key配置"
	if params.StrategyType != nil {
		summary += " 策略:" + string(*params.StrategyType)
	}
	if params.SegmentStep != nil {
		summary += " 步长:" + strconv.FormatInt(*params.SegmentStep, 10)
	}
	audit.Log(operator, "update", "business_key", key, oldBk, params, summary)

	if params.DailyEstimate != nil {
		if m := monitor.Get(); m != nil {
			m.SetDailyEstimate(key, *params.DailyEstimate)
		}
	}

	writeJSON(w, http.StatusOK, bk)
}

func DisableBusinessKeyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	key := vars["key"]
	if err := business.DisableKey(key); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	audit.Log(operator, "disable", "business_key", key, nil, nil, "禁用业务Key")
	writeJSON(w, http.StatusOK, map[string]string{"status": "disabled"})
}

func EnableBusinessKeyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	key := vars["key"]
	if err := business.EnableKey(key); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	audit.Log(operator, "enable", "business_key", key, nil, nil, "启用业务Key")
	writeJSON(w, http.StatusOK, map[string]string{"status": "enabled"})
}

func ListTokensHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	key := vars["key"]
	tokens, err := business.ListTokens(key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, tokens)
}

func CreateTokenHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	key := vars["key"]

	var params struct {
		TokenName string     `json:"token_name"`
		Days      int        `json:"days"`
		CreatedBy string     `json:"created_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	createParams := business.CreateTokenParams{
		TokenName: params.TokenName,
		CreatedBy: params.CreatedBy,
	}
	if createParams.CreatedBy == "" {
		createParams.CreatedBy = getOperator(r)
	}
	if createParams.CreatedBy == "" {
		createParams.CreatedBy = "admin"
	}
	if params.Days > 0 {
		exp := time.Now().AddDate(0, 0, params.Days)
		createParams.ExpiresAt = &exp
	}

	tok, err := business.CreateToken(key, createParams)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	audit.Log(createParams.CreatedBy, "create_token", "token", key, nil, createParams, "创建API Token: "+params.TokenName)
	writeJSON(w, http.StatusOK, tok)
}

func RevokeTokenHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	token := vars["token"]
	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	if err := business.RevokeToken(token, operator); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	audit.Log(operator, "revoke_token", "token", token[:8]+"...", nil, nil, "吊销API Token")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func ListNodesHandler(w http.ResponseWriter, r *http.Request) {
	nodes, err := snowflake.ListWorkerNodes()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, nodes)
}

func RecycleWorkerHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	idStr := vars["id"]
	id, err := strconv.Atoi(idStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}
	if err := snowflake.RecycleWorkerID(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	audit.Log(operator, "recycle", "worker_id", idStr, nil, nil, "回收WorkerID")
	writeJSON(w, http.StatusOK, map[string]string{"status": "recycled"})
}

func GetQPSHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]
	data, err := monitor.GetQPSLastHour(bizKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func GetAllQPSHandler(w http.ResponseWriter, r *http.Request) {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	keyNames := make([]string, 0, len(keys))
	for _, k := range keys {
		keyNames = append(keyNames, k.BusinessKey)
	}
	data, err := monitor.GetAllBusinessQPSLastHour(keyNames)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func GetSegmentUsageHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	nodeIP := vars["nodeIP"]
	data, err := monitor.GetSegmentUsageLastHour(nodeIP)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func GetBufferSwitchesHandler(w http.ResponseWriter, r *http.Request) {
	data, err := monitor.GetBufferSwitches()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func GetClockRollbacksHandler(w http.ResponseWriter, r *http.Request) {
	data, err := monitor.GetClockRollbacks()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func GetAlertsHandler(w http.ResponseWriter, r *http.Request) {
	mon := monitor.Get()
	alerts := []string{}
	if mon != nil {
		alerts = mon.GetAlerts()
	}
	writeJSON(w, http.StatusOK, alerts)
}

func GetBufferStatusHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]
	mgr := segment.GetManager()
	status := map[string]interface{}{}
	if mgr != nil {
		status = mgr.GetBufferStatus(bizKey)
	}
	writeJSON(w, http.StatusOK, status)
}

func ListAuditLogsHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var (
		startTime, endTime *time.Time
	)
	if s := q.Get("start"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			startTime = &t
		}
	}
	if s := q.Get("end"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			endTime = &t
		}
	}
	targetType := q.Get("target_type")
	targetKey := q.Get("target_key")
	action := q.Get("action")
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	logs, total, err := audit.List(startTime, endTime, targetType, targetKey, action, limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"list":  logs,
		"total": total,
	})
}

func RecycleIDHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]
	if bizKey == "" {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	tokenBizKey, _ := middleware.GetBizKeyFromCtx(r.Context())
	if tokenBizKey != "_admin_internal" && tokenBizKey != bizKey {
		writeErr(w, http.StatusForbidden, customerr.ErrForbidden)
		return
	}

	bk, err := business.ValidateKeyForGenerate(bizKey)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}

	if bk.StrategyType != model.StrategySegment {
		writeErr(w, http.StatusBadRequest, customerr.New(customerr.CodeInvalidParam, "only segment strategy supports recycle"))
		return
	}

	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	if len(body.IDs) > 1000 {
		writeErr(w, http.StatusBadRequest, customerr.ErrBatchTooLarge)
		return
	}

	rcm := recycle.GetManager()
	if rcm == nil {
		writeErr(w, http.StatusInternalServerError, customerr.ErrInternalError)
		return
	}

	maxAllocatedID := bk.MaxID
	if mgr := segment.GetManager(); mgr != nil {
		curMax := mgr.GetCurrentMaxID(bizKey)
		if curMax > maxAllocatedID {
			maxAllocatedID = curMax
		}
	}

	if err := rcm.RecycleIDs(bizKey, body.IDs, maxAllocatedID); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"recycled_count": len(body.IDs),
	})
}

func GetQuotaUsageHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]

	bk, err := business.GetBusinessKey(bizKey)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}

	qm := quota.GetManager()
	used := int64(0)
	if qm != nil && bk.DailyQuota > 0 {
		used, err = qm.GetUsage(bizKey)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"business_key": bizKey,
		"daily_quota":  bk.DailyQuota,
		"used":         used,
		"remaining":    bk.DailyQuota - used,
		"percentage":   0.0,
		"reset_seconds": quota.GetManager().GetRetryAfter(),
	})
}

func GetAllQuotaUsageHandler(w http.ResponseWriter, r *http.Request) {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	qm := quota.GetManager()
	result := make([]map[string]interface{}, 0, len(keys))

	for _, bk := range keys {
		used := int64(0)
		remaining := int64(0)
		percentage := 0.0
		resetSeconds := int64(0)

		if qm != nil && bk.DailyQuota > 0 {
			used, _ = qm.GetUsage(bk.BusinessKey)
			remaining = bk.DailyQuota - used
			if remaining < 0 {
				remaining = 0
			}
			if bk.DailyQuota > 0 {
				percentage = float64(used) / float64(bk.DailyQuota) * 100
			}
			resetSeconds = qm.GetRetryAfter()
		}

		result = append(result, map[string]interface{}{
			"business_key":  bk.BusinessKey,
			"daily_quota":   bk.DailyQuota,
			"used":          used,
			"remaining":     remaining,
			"percentage":    percentage,
			"reset_seconds": resetSeconds,
		})
	}

	writeJSON(w, http.StatusOK, result)
}

func ListRecyclePoolsHandler(w http.ResponseWriter, r *http.Request) {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	rcm := recycle.GetManager()
	result := make([]map[string]interface{}, 0)

	if rcm == nil {
		for _, k := range keys {
			result = append(result, map[string]interface{}{
				"business_key": k.BusinessKey,
				"strategy":     k.StrategyType,
				"pool_size":    0,
			})
		}
	} else {
		keyNames := make([]string, 0, len(keys))
		for _, k := range keys {
			if k.StrategyType == model.StrategySegment {
				keyNames = append(keyNames, k.BusinessKey)
			}
		}
		pools, _ := rcm.ListAllPools(keyNames)
		for _, k := range keys {
			size := int64(0)
			if k.StrategyType == model.StrategySegment {
				size = pools[k.BusinessKey]
			}
			result = append(result, map[string]interface{}{
				"business_key": k.BusinessKey,
				"strategy":     k.StrategyType,
				"pool_size":    size,
			})
		}
	}

	writeJSON(w, http.StatusOK, result)
}

func GetRecyclePoolHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]

	bk, err := business.GetBusinessKey(bizKey)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}

	rcm := recycle.GetManager()
	size := int64(0)
	if rcm != nil && bk.StrategyType == model.StrategySegment {
		size, err = rcm.GetPoolSize(bizKey)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"business_key": bizKey,
		"strategy":     bk.StrategyType,
		"pool_size":    size,
	})
}

func ClearRecyclePoolHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]

	bk, err := business.GetBusinessKey(bizKey)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}

	rcm := recycle.GetManager()
	if rcm != nil && bk.StrategyType == model.StrategySegment {
		if err := rcm.ClearPool(bizKey); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}

	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}
	audit.Log(operator, "clear_recycle_pool", "recycle_pool", bizKey, nil, nil, "清空回收池")

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status": "cleared",
	})
}

func ListAlerts24hHandler(w http.ResponseWriter, r *http.Request) {
	alerts, err := analysis.ListAlerts24h()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, alerts)
}

func GetAlertStatsHandler(w http.ResponseWriter, r *http.Request) {
	stats, err := analysis.GetAlertStats24h()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func ListUnacknowledgedAlertsHandler(w http.ResponseWriter, r *http.Request) {
	alerts, err := analysis.ListUnacknowledgedAlerts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, alerts)
}

func AcknowledgeAlertHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	idStr := vars["id"]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}

	operator := getOperator(r)
	if operator == "" {
		operator = "admin"
	}

	if err := analysis.AcknowledgeAlert(id, operator); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "acknowledged"})
}

func GetRateData24hHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	bizKey := vars["bizKey"]
	if bizKey == "" {
		writeErr(w, http.StatusBadRequest, customerr.ErrInvalidParam)
		return
	}
	data, err := analysis.GetRateData24h(bizKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func GetSegmentHealthHandler(w http.ResponseWriter, r *http.Request) {
	data, err := analysis.GetSegmentHealthData()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func AlertStreamHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, customerr.ErrInternalError)
		return
	}

	engine := analysis.Get()
	if engine == nil {
		writeErr(w, http.StatusInternalServerError, customerr.ErrInternalError)
		return
	}

	alertCh := engine.SubscribeAlerts()
	defer engine.UnsubscribeAlerts(alertCh)

	ctx := r.Context()

	unackAlerts, err := analysis.ListUnacknowledgedAlerts()
	if err != nil {
		unackAlerts = []*model.AlertEvent{}
	}
	initData := map[string]interface{}{
		"unacknowledged_count": len(unackAlerts),
		"recent_alerts":        unackAlerts,
	}
	initJSON, _ := json.Marshal(initData)
	fmt.Fprintf(w, "event: init\ndata: %s\n\n", string(initJSON))
	flusher.Flush()

	heartbeatTicker := time.NewTicker(15 * time.Second)
	defer heartbeatTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeatTicker.C:
			fmt.Fprintf(w, "event: heartbeat\ndata: %d\n\n", time.Now().Unix())
			flusher.Flush()
		case alert, ok := <-alertCh:
			if !ok {
				return
			}
			alertJSON, _ := json.Marshal(alert)
			fmt.Fprintf(w, "event: alert\ndata: %s\n\n", string(alertJSON))
			flusher.Flush()
		}
	}
}

func init() {
	_ = strings.TrimSpace
}
