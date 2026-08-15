package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/idgen/id-gen-service/internal/analysis"
	"github.com/idgen/id-gen-service/internal/business"
	"github.com/idgen/id-gen-service/internal/config"
	"github.com/idgen/id-gen-service/internal/db"
	"github.com/idgen/id-gen-service/internal/httpapi"
	"github.com/idgen/id-gen-service/internal/model"
	"github.com/idgen/id-gen-service/internal/monitor"
	"github.com/idgen/id-gen-service/internal/quota"
	"github.com/idgen/id-gen-service/internal/ratelimit"
	"github.com/idgen/id-gen-service/internal/recycle"
	rediscli "github.com/idgen/id-gen-service/internal/redis"
	"github.com/idgen/id-gen-service/internal/segment"
	"github.com/idgen/id-gen-service/internal/snowflake"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
	"github.com/idgen/id-gen-service/pkg/utils"
)

type IDGenServer struct {
	UnimplementedIDGenServiceServer
}

func (s *IDGenServer) GenerateID(ctx context.Context, req *GenerateIDRequest) (*GenerateIDResponse, error) {
	bizKey, err := validateGRPCAuth(ctx, req.BizKey)
	if err != nil {
		return nil, err
	}

	bk, err := business.ValidateKeyForGenerate(bizKey)
	if err != nil {
		return &GenerateIDResponse{Code: int32(http.StatusForbidden), Message: err.Error()}, nil
	}

	var id int64
	switch bk.StrategyType {
	case model.StrategySnowflake:
		id, err = snowflake.Get().NextID()
	case model.StrategySegment:
		id, err = segment.GetManager().NextID(bizKey)
		if err == nil {
			if m := monitor.Get(); m != nil {
				m.RecordQPS(bizKey, 1)
				m.RecordSegmentUsage(1)
			}
		}
	}

	if err != nil {
		if appErr, ok := err.(*customerr.AppError); ok {
			return &GenerateIDResponse{Code: int32(appErr.Code), Message: appErr.Message}, nil
		}
		return &GenerateIDResponse{Code: int32(customerr.CodeInternalError), Message: err.Error()}, nil
	}

	if m := monitor.Get(); m != nil {
		m.RecordQPS(bizKey, 1)
	}

	if a := analysis.Get(); a != nil {
		a.RecordGeneratedID(bizKey, id, bk.StrategyType)
	}

	return &GenerateIDResponse{Id: id, Code: 0, Message: "success"}, nil
}

func (s *IDGenServer) GenerateBatchID(ctx context.Context, req *GenerateBatchIDRequest) (*GenerateBatchIDResponse, error) {
	if req.Count <= 0 || req.Count > 1000 {
		return &GenerateBatchIDResponse{Code: int32(customerr.CodeBatchTooLarge), Message: "count must be 1-1000"}, nil
	}

	bizKey, err := validateGRPCAuth(ctx, req.BizKey)
	if err != nil {
		return nil, err
	}

	bk, err := business.ValidateKeyForGenerate(bizKey)
	if err != nil {
		return &GenerateBatchIDResponse{Code: int32(http.StatusForbidden), Message: err.Error()}, nil
	}

	var ids []int64
	switch bk.StrategyType {
	case model.StrategySnowflake:
		ids, err = snowflake.Get().NextBatchID(int(req.Count))
	case model.StrategySegment:
		ids, err = segment.GetManager().NextBatchID(bizKey, int(req.Count))
		if err == nil {
			if m := monitor.Get(); m != nil {
				m.RecordSegmentUsage(int64(len(ids)))
			}
		}
	}

	if err != nil {
		if appErr, ok := err.(*customerr.AppError); ok {
			return &GenerateBatchIDResponse{Code: int32(appErr.Code), Message: appErr.Message}, nil
		}
		return &GenerateBatchIDResponse{Code: int32(customerr.CodeInternalError), Message: err.Error()}, nil
	}

	if mon := monitor.Get(); mon != nil {
		mon.RecordQPS(bizKey, int64(len(ids)))
	}

	if a := analysis.Get(); a != nil {
		for _, id := range ids {
			a.RecordGeneratedID(bizKey, id, bk.StrategyType)
		}
	}

	return &GenerateBatchIDResponse{Ids: ids, Count: int32(len(ids)), Code: 0, Message: "success"}, nil
}

func (s *IDGenServer) DecodeSnowflake(ctx context.Context, req *DecodeSnowflakeRequest) (*DecodeSnowflakeResponse, error) {
	ts, workerID, seq := snowflake.DecodeID(req.Id)
	return &DecodeSnowflakeResponse{
		Timestamp: ts,
		Datetime:  utils.FromTimestampMillis(ts).Format("2006-01-02 15:04:05.000"),
		WorkerId:  workerID,
		Sequence:  seq,
		Code:      0,
		Message:   "success",
	}, nil
}

func validateGRPCAuth(ctx context.Context, reqBizKey string) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", status.Errorf(codes.Unauthenticated, "missing metadata")
	}

	auths := md.Get("authorization")
	if len(auths) == 0 {
		return "", status.Errorf(codes.Unauthenticated, "missing authorization")
	}

	tokenStr := ""
	if len(auths[0]) > 7 && (auths[0][:7] == "Bearer " || auths[0][:7] == "bearer ") {
		tokenStr = auths[0][7:]
	} else {
		tokenStr = auths[0]
	}

	bizKey, err := business.ValidateToken(tokenStr)
	if err != nil {
		return "", status.Errorf(codes.PermissionDenied, err.Error())
	}

	if bizKey != "_admin_internal" && bizKey != reqBizKey {
		return "", status.Errorf(codes.PermissionDenied, "token mismatch with biz_key")
	}

	return reqBizKey, nil
}

func main() {
	cfg := config.Load()

	log.Println("=== ID Gen Service Starting ===")
	log.Printf("Node IP: %s", cfg.Server.NodeIP)
	log.Printf("HTTP Port: %d, gRPC Port: %d", cfg.Server.HTTPPort, cfg.Server.GRPCPort)

	if err := db.Init(&cfg.DB); err != nil {
		log.Fatalf("DB init failed: %v", err)
	}
	defer db.Close()

	if err := rediscli.Init(&cfg.Redis); err != nil {
		log.Fatalf("Redis init failed: %v", err)
	}
	defer rediscli.Close()

	monitor.Init(cfg.Server.NodeIP)

	segment.Init()

	quota.Init()
	ratelimit.Init()
	recycle.Init()
	analysis.Init()
	defer analysis.Shutdown()

	if err := snowflake.Init(&cfg.Server); err != nil {
		log.Fatalf("Snowflake init failed: %v", err)
	}
	defer snowflake.Shutdown()

	loadDailyEstimates()

	execDir, _ := os.Executable()
	staticDir := filepath.Join(filepath.Dir(execDir), "web")
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		staticDir = filepath.Join(".", "web")
		if _, err := os.Stat(staticDir); os.IsNotExist(err) {
			staticDir = "/app/web"
		}
	}
	log.Printf("Static dir: %s", staticDir)

	router := httpapi.NewRouter(staticDir)

	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.HTTPPort),
		Handler: router,
	}

	grpcServer := grpc.NewServer()
	RegisterIDGenServiceServer(grpcServer, &IDGenServer{})

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("[HTTP] server listening on :%d", cfg.Server.HTTPPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[HTTP] server error: %v", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Server.GRPCPort))
		if err != nil {
			log.Printf("[gRPC] listen failed: %v", err)
			return
		}
		log.Printf("[gRPC] server listening on :%d", cfg.Server.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("[gRPC] server error: %v", err)
		}
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	log.Println("Shutting down...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	httpServer.Shutdown(shutdownCtx)
	grpcServer.GracefulStop()
	wg.Wait()

	log.Println("=== ID Gen Service Stopped ===")
}

func loadDailyEstimates() {
	keys, err := business.ListBusinessKeys()
	if err != nil {
		log.Printf("[Monitor] load daily estimates failed: %v", err)
		return
	}
	mon := monitor.Get()
	if mon == nil {
		return
	}
	for _, k := range keys {
		mon.SetDailyEstimate(k.BusinessKey, k.DailyEstimate)
	}
	log.Printf("[Monitor] loaded %d business daily estimates", len(keys))
}
