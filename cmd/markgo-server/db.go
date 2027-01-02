package main

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// openAppDB 打开统一的 data/data.db，初始化用户、知识库与权限表，并自动迁移旧版 users.db / workspaces.db。
func openAppDB(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "data.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	_, err = db.Exec(`
PRAGMA busy_timeout=5000;
PRAGMA foreign_keys=ON;
PRAGMA journal_mode=WAL;

CREATE TABLE IF NOT EXISTS schema_meta (
	key   TEXT PRIMARY KEY NOT NULL,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
	email         TEXT PRIMARY KEY NOT NULL,
	display_name  TEXT NOT NULL DEFAULT '',
	role          TEXT NOT NULL DEFAULT 'member',
	disabled      INTEGER NOT NULL DEFAULT 0,
	password_hash TEXT NOT NULL,
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS workspaces (
	id          TEXT PRIMARY KEY NOT NULL,
	name        TEXT NOT NULL,
	path        TEXT NOT NULL UNIQUE,
	is_default  INTEGER NOT NULL DEFAULT 0,
	owner_email TEXT NOT NULL DEFAULT '',
	visibility  TEXT NOT NULL DEFAULT 'shared',
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS workspace_members (
	workspace_id TEXT NOT NULL,
	user_email   TEXT NOT NULL,
	permission   TEXT NOT NULL CHECK(permission IN ('read', 'write')),
	created_at   TEXT NOT NULL,
	PRIMARY KEY (workspace_id, user_email),
	FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
	FOREIGN KEY (user_email) REFERENCES users(email) ON DELETE CASCADE
);
`)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	// 兼容可能已存在的旧结构
	_, _ = db.Exec(`ALTER TABLE workspaces ADD COLUMN owner_email TEXT NOT NULL DEFAULT ''`)
	_, _ = db.Exec(`ALTER TABLE workspaces ADD COLUMN visibility TEXT NOT NULL DEFAULT 'shared'`)

	if err := migrateLegacyUsersDB(db, filepath.Join(dataDir, "users.db")); err != nil {
		log.Printf("[DB] 迁移旧版 users.db 失败（已跳过）: %v", err)
	}
	if err := migrateLegacyWorkspacesDB(db, filepath.Join(dataDir, "workspaces.db")); err != nil {
		log.Printf("[DB] 迁移旧版 workspaces.db 失败（已跳过）: %v", err)
	}
	return db, nil
}

func hasSchemaMeta(db *sql.DB, key string) bool {
	var v string
	return db.QueryRow(`SELECT value FROM schema_meta WHERE key = ?`, key).Scan(&v) == nil
}

func setSchemaMeta(db *sql.DB, key, val string) {
	_, _ = db.Exec(`INSERT OR REPLACE INTO schema_meta (key, value) VALUES (?, ?)`, key, val)
}

func migrateLegacyUsersDB(dst *sql.DB, legacyPath string) error {
	if hasSchemaMeta(dst, "migrated_users_db") {
		return nil
	}
	if _, err := os.Stat(legacyPath); err != nil {
		return nil
	}
	var count int
	if err := dst.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		setSchemaMeta(dst, "migrated_users_db", "skipped_nonempty")
		return nil
	}

	src, err := sql.Open("sqlite", legacyPath)
	if err != nil {
		return err
	}
	defer src.Close()

	rows, err := src.Query(`SELECT email, display_name, role, disabled, password_hash, created_at, updated_at FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()

	tx, err := dst.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	imported := 0
	for rows.Next() {
		var email, displayName, role, pwHash, createdAt, updatedAt string
		var disabled int
		if err := rows.Scan(&email, &displayName, &role, &disabled, &pwHash, &createdAt, &updatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO users (email, display_name, role, disabled, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			email, displayName, role, disabled, pwHash, createdAt, updatedAt,
		); err != nil {
			return err
		}
		imported++
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	setSchemaMeta(dst, "migrated_users_db", "done")
	log.Printf("[DB] 已从旧版 users.db 迁移 %d 个账号到 data.db", imported)
	return nil
}

func migrateLegacyWorkspacesDB(dst *sql.DB, legacyPath string) error {
	if hasSchemaMeta(dst, "migrated_workspaces_db") {
		return nil
	}
	if _, err := os.Stat(legacyPath); err != nil {
		return nil
	}
	var count int
	if err := dst.QueryRow(`SELECT COUNT(*) FROM workspaces`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		setSchemaMeta(dst, "migrated_workspaces_db", "skipped_nonempty")
		return nil
	}

	src, err := sql.Open("sqlite", legacyPath)
	if err != nil {
		return err
	}
	defer src.Close()

	rows, err := src.Query(`SELECT id, name, path, is_default, created_at, updated_at FROM workspaces`)
	if err != nil {
		return err
	}
	defer rows.Close()

	tx, err := dst.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	imported := 0
	for rows.Next() {
		var id, name, p, createdAt, updatedAt string
		var isDefault int
		if err := rows.Scan(&id, &name, &p, &isDefault, &createdAt, &updatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO workspaces (id, name, path, is_default, owner_email, visibility, created_at, updated_at) VALUES (?, ?, ?, ?, '', 'shared', ?, ?)`,
			id, name, p, isDefault, createdAt, updatedAt,
		); err != nil {
			return err
		}
		imported++
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	setSchemaMeta(dst, "migrated_workspaces_db", "done")
	log.Printf("[DB] 已从旧版 workspaces.db 迁移 %d 个知识库到 data.db", imported)
	return nil
}
