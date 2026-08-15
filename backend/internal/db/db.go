package db

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idgen/id-gen-service/internal/config"
)

var Pool *pgxpool.Pool

func Init(cfg *config.DBConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	connStr := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable pool_max_conns=50",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.Name)

	poolCfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return fmt.Errorf("parse db config failed: %w", err)
	}

	poolCfg.MaxConnLifetime = time.Hour
	poolCfg.MaxConnIdleTime = 30 * time.Minute
	poolCfg.HealthCheckPeriod = time.Minute

	Pool, err = pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("create db pool failed: %w", err)
	}

	if err = Pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping db failed: %w", err)
	}

	if err := runMigrations(ctx); err != nil {
		log.Printf("[DB] migration warning: %v", err)
	}

	log.Println("[DB] connection pool initialized successfully")
	return nil
}

func Close() {
	if Pool != nil {
		Pool.Close()
		log.Println("[DB] connection pool closed")
	}
}

func ExecTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func runMigrations(ctx context.Context) error {
	migrations := []struct {
		colName string
		colDef  string
	}{
		{"daily_quota", "BIGINT NOT NULL DEFAULT 0"},
		{"rps_limit", "BIGINT NOT NULL DEFAULT 0"},
	}

	for _, m := range migrations {
		var exists bool
		err := Pool.QueryRow(ctx,
			`SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name = 'business_keys' AND column_name = $1
			)`, m.colName).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check column %s: %w", m.colName, err)
		}
		if !exists {
			alterSQL := fmt.Sprintf(`ALTER TABLE business_keys ADD COLUMN %s %s`, m.colName, m.colDef)
			if _, err := Pool.Exec(ctx, alterSQL); err != nil {
				return fmt.Errorf("add column %s: %w", m.colName, err)
			}
			log.Printf("[DB] migration: added column %s to business_keys", m.colName)
		}
	}

	var tableExists bool
	err := Pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_name = 'alert_events'
		)`).Scan(&tableExists)
	if err != nil {
		return fmt.Errorf("check alert_events table: %w", err)
	}
	if !tableExists {
		_, err = Pool.Exec(ctx, `
			CREATE TABLE alert_events (
				id BIGSERIAL PRIMARY KEY,
				business_key VARCHAR(128) NOT NULL,
				alert_type VARCHAR(64) NOT NULL,
				severity VARCHAR(16) NOT NULL CHECK (severity IN ('warning', 'critical')),
				message TEXT NOT NULL,
				context_json JSONB DEFAULT '{}'::JSONB,
				created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				acknowledged BOOLEAN NOT NULL DEFAULT FALSE,
				acknowledged_at TIMESTAMPTZ,
				acknowledged_by VARCHAR(128)
			)
		`)
		if err != nil {
			return fmt.Errorf("create alert_events table: %w", err)
		}
		_, _ = Pool.Exec(ctx, `CREATE INDEX idx_alert_events_created_at ON alert_events(created_at)`)
		_, _ = Pool.Exec(ctx, `CREATE INDEX idx_alert_events_business_key ON alert_events(business_key)`)
		_, _ = Pool.Exec(ctx, `CREATE INDEX idx_alert_events_acknowledged ON alert_events(acknowledged)`)
		_, _ = Pool.Exec(ctx, `CREATE INDEX idx_alert_events_severity ON alert_events(severity)`)
		log.Printf("[DB] migration: created alert_events table")
	} else {
		alertCols := []struct {
			colName string
			colDef  string
		}{
			{"acknowledged_at", "TIMESTAMPTZ"},
			{"acknowledged_by", "VARCHAR(128)"},
		}
		for _, ac := range alertCols {
			var colExists bool
			err := Pool.QueryRow(ctx,
				`SELECT EXISTS (
					SELECT 1 FROM information_schema.columns
					WHERE table_name = 'alert_events' AND column_name = $1
				)`, ac.colName).Scan(&colExists)
			if err == nil && !colExists {
				alterSQL := fmt.Sprintf(`ALTER TABLE alert_events ADD COLUMN %s %s`, ac.colName, ac.colDef)
				Pool.Exec(ctx, alterSQL)
				log.Printf("[DB] migration: added column %s to alert_events", ac.colName)
			}
		}
	}

	return nil
}
