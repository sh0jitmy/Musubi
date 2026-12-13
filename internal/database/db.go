// Copyright 2026 Musubi Contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Author: sh0jitmy

// Package database handles CGO-free sqlite and postgresql initialization, database connection pools,
// schemas, automatic migrations, and data seeding using ent.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	entsql "entgo.io/ent/dialect/sql"
	sqlite "github.com/glebarez/go-sqlite"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/sh0jitmy/musubi/ent"
	"github.com/sh0jitmy/musubi/ent/user"
	"golang.org/x/crypto/bcrypt"
)

var migrationMu sync.Mutex

func init() {
	if !slices.Contains(sql.Drivers(), "sqlite3") {
		sql.Register("sqlite3", &sqlite.Driver{})
	}
}

// NewClient は指定されたドライバー (sqlite / postgres) と DSN を用いてデータベースに接続し、
// 接続プール設定および自動マイグレーションが適用された ent.Client を返します。
func NewClient(ctx context.Context, driver, dsn string) (*ent.Client, error) {
	var db *sql.DB
	var err error
	var dialect string

	switch driver {
	case "postgres", "pgx":
		dialect = "postgres"
		db, err = sql.Open("pgx", dsn)
		if err != nil {
			return nil, fmt.Errorf("failed to open postgres database: %w", err)
		}
	case "sqlite", "sqlite3":
		dialect = "sqlite3"
		db, err = sql.Open("sqlite", dsn)
		if err != nil {
			return nil, fmt.Errorf("failed to open sqlite database: %w", err)
		}
		pragmaSQL := "PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;"
		if !strings.Contains(dsn, ":memory:") && !strings.Contains(dsn, "mode=memory") {
			pragmaSQL += " PRAGMA journal_mode = WAL; PRAGMA synchronous = NORMAL;"
		}
		if _, pErr := db.ExecContext(ctx, pragmaSQL); pErr != nil {
			slog.Warn("Failed to execute SQLite PRAGMA initialization", "error", pErr)
		}
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", driver)
	}

	// 接続プールの最適設定 (database-design:2 準拠)
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(0) // インメモリDBやローカルの接続維持のため無制限

	drv := entsql.OpenDB(dialect, db)
	client := ent.NewClient(ent.Driver(drv))

	// 自動マイグレーションの実行 (Atlasのテーブル生成競合を防ぐため排他制御)
	migrationMu.Lock()
	migrationErr := client.Schema.Create(ctx)
	migrationMu.Unlock()
	if migrationErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to apply automatic schema migration: %w", migrationErr)
	}

	return client, nil
}

// SeedAdminUser はデータベースに初期管理者 (admin) ユーザーが存在しない場合、自動投入します。
func SeedAdminUser(ctx context.Context, client *ent.Client) error {
	exists, err := client.User.Query().
		Where(user.Username("admin")).
		Exist(ctx)
	if err != nil {
		return fmt.Errorf("failed to check admin user existence: %w", err)
	}

	if !exists {
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte("admin-pass"), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("failed to hash seed password: %w", err)
		}

		_, err = client.User.Create().
			SetUsername("admin").
			SetPasswordHash(string(hashedPassword)).
			Save(ctx)
		if err != nil {
			return fmt.Errorf("failed to create seed admin user: %w", err)
		}
		slog.Info("Successfully seeded admin user in DB")
	}

	return nil
}
