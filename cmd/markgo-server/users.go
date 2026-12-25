package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	roleAdmin  = "admin"
	roleMember = "member"
)

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]{2,}$`)

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

type storedUser struct {
	Email        string `json:"email"`
	Username     string `json:"username,omitempty"` // 兼容旧版 users.json 迁移
	DisplayName  string `json:"displayName,omitempty"`
	Role         string `json:"role"`
	Disabled     bool   `json:"disabled,omitempty"`
	PasswordHash string `json:"passwordHash"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// PublicUser 返回给前端的用户视图（不包含密码哈希）
type PublicUser struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitempty"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

func (u storedUser) public() PublicUser {
	return PublicUser{
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Disabled:    u.Disabled,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

type userStore struct {
	mu sync.Mutex
	db *sql.DB
}

func newUserStore(dataDir string) (*userStore, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "users.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	_, err = db.Exec(`
PRAGMA busy_timeout=5000;
PRAGMA foreign_keys=ON;
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS users (
	email         TEXT PRIMARY KEY NOT NULL,
	display_name  TEXT NOT NULL DEFAULT '',
	role          TEXT NOT NULL DEFAULT 'member',
	disabled      INTEGER NOT NULL DEFAULT 0,
	password_hash TEXT NOT NULL,
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL
);
`)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &userStore{db: db}
	if err := s.migrateLegacyJSON(filepath.Join(dataDir, "users.json")); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *userStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// migrateLegacyJSON 若存在旧版 users.json 且数据库尚无记录，则自动迁移入库并备份旧文件
func (s *userStore) migrateLegacyJSON(jsonPath string) error {
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if s.hasUsers() {
		return nil
	}
	var list []storedUser
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("解析旧版 users.json 失败: %w", err)
	}
	migrated := 0
	for _, u := range list {
		email := normalizeEmail(u.Email)
		if email == "" {
			email = normalizeEmail(u.Username)
		}
		if email == "" || u.PasswordHash == "" {
			continue
		}
		if u.Role != roleAdmin {
			u.Role = roleMember
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if u.CreatedAt == "" {
			u.CreatedAt = now
		}
		if u.UpdatedAt == "" {
			u.UpdatedAt = now
		}
		disabledInt := 0
		if u.Disabled {
			disabledInt = 1
		}
		_, err := s.db.Exec(
			`INSERT OR IGNORE INTO users (email, display_name, role, disabled, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			email, strings.TrimSpace(u.DisplayName), u.Role, disabledInt, u.PasswordHash, u.CreatedAt, u.UpdatedAt,
		)
		if err != nil {
			return err
		}
		migrated++
	}
	if migrated > 0 {
		log.Printf("[AUTH] migrated %d user(s) from users.json to users.db", migrated)
	}
	_ = os.Rename(jsonPath, jsonPath+".migrated")
	return nil
}

// bootstrapFromEnv 仅在尚未初始化任何用户时，从环境变量导入初始管理员或团队成员
func (s *userStore) bootstrapFromEnv(adminEmail, adminPass, singlePass, legacyUsers string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.countLocked() > 0 {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	added := 0

	add := func(email, displayName, password, role string) error {
		email = normalizeEmail(email)
		if !emailRe.MatchString(email) {
			return fmt.Errorf("无效的邮箱地址: %q", email)
		}
		if password == "" {
			return nil
		}
		hash, err := hashPassword(password)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(
			`INSERT OR IGNORE INTO users (email, display_name, role, disabled, password_hash, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?, ?)`,
			email, strings.TrimSpace(displayName), role, hash, now, now,
		)
		if err != nil {
			return err
		}
		added++
		return nil
	}

	if adminPass == "" && singlePass != "" {
		adminPass = singlePass
	}
	if adminPass != "" && strings.TrimSpace(adminEmail) != "" {
		if err := add(adminEmail, "管理员", adminPass, roleAdmin); err != nil {
			return err
		}
		log.Printf("[AUTH] bootstrapped admin from env email=%s", normalizeEmail(adminEmail))
	}

	first := added == 0
	for _, pair := range strings.Split(legacyUsers, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		email, p, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		role := roleMember
		if first {
			role = roleAdmin
			first = false
		}
		if err := add(email, "", strings.TrimSpace(p), role); err != nil {
			return err
		}
	}
	return nil
}

func (s *userStore) countLocked() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n
}

func (s *userStore) hasUsers() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.countLocked() > 0
}

func scanUser(scanner interface{ Scan(dest ...any) error }) (storedUser, error) {
	var u storedUser
	var disabledInt int
	err := scanner.Scan(&u.Email, &u.DisplayName, &u.Role, &disabledInt, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	u.Disabled = disabledInt != 0
	return u, err
}

func (s *userStore) getLocked(email string) (storedUser, bool) {
	row := s.db.QueryRow(
		`SELECT email, display_name, role, disabled, password_hash, created_at, updated_at FROM users WHERE email = ?`,
		normalizeEmail(email),
	)
	u, err := scanUser(row)
	if err != nil {
		return storedUser{}, false
	}
	return u, true
}

func (s *userStore) get(email string) (storedUser, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getLocked(email)
}

func (s *userStore) list() []PublicUser {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT email, display_name, role, disabled, password_hash, created_at, updated_at
		FROM users
		ORDER BY CASE WHEN role = 'admin' THEN 0 ELSE 1 END, email ASC
	`)
	if err != nil {
		return []PublicUser{}
	}
	defer rows.Close()
	out := make([]PublicUser, 0)
	for rows.Next() {
		if u, err := scanUser(rows); err == nil {
			out = append(out, u.public())
		}
	}
	return out
}

func (s *userStore) authenticate(email, password string) (PublicUser, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	email = normalizeEmail(email)
	if email == "" || password == "" {
		return PublicUser{}, false
	}
	u, ok := s.getLocked(email)
	if !ok || u.Disabled {
		return PublicUser{}, false
	}
	if !verifyPassword(u.PasswordHash, password) {
		return PublicUser{}, false
	}
	return u.public(), true
}

func (s *userStore) create(email, displayName, password, role string) (PublicUser, error) {
	email = normalizeEmail(email)
	if !emailRe.MatchString(email) {
		return PublicUser{}, errors.New("请输入有效的邮箱地址")
	}
	if len(password) < 6 {
		return PublicUser{}, errors.New("密码长度至少为 6 位")
	}
	if role != roleAdmin {
		role = roleMember
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.getLocked(email); exists {
		return PublicUser{}, fmt.Errorf("邮箱 %q 已注册", email)
	}
	// 首个创建的账号强制为管理员
	if s.countLocked() == 0 {
		role = roleAdmin
	}
	hash, err := hashPassword(password)
	if err != nil {
		return PublicUser{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	u := storedUser{
		Email:        email,
		DisplayName:  strings.TrimSpace(displayName),
		Role:         role,
		PasswordHash: hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	_, err = s.db.Exec(
		`INSERT INTO users (email, display_name, role, disabled, password_hash, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?, ?)`,
		u.Email, u.DisplayName, u.Role, u.PasswordHash, u.CreatedAt, u.UpdatedAt,
	)
	if err != nil {
		return PublicUser{}, err
	}
	return u.public(), nil
}

type userPatch struct {
	DisplayName *string `json:"displayName"`
	Role        *string `json:"role"`
	Disabled    *bool   `json:"disabled"`
	Password    *string `json:"password"`
}

func (s *userStore) activeAdminsLocked(exclude string) int {
	var n int
	_ = s.db.QueryRow(
		`SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0 AND email != ?`,
		normalizeEmail(exclude),
	).Scan(&n)
	return n
}

func (s *userStore) update(email string, patch userPatch) (PublicUser, error) {
	email = normalizeEmail(email)
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.getLocked(email)
	if !ok {
		return PublicUser{}, errors.New("用户不存在")
	}
	next := u
	if patch.DisplayName != nil {
		next.DisplayName = strings.TrimSpace(*patch.DisplayName)
	}
	if patch.Role != nil {
		if *patch.Role != roleAdmin && *patch.Role != roleMember {
			return PublicUser{}, errors.New("无效的角色类型")
		}
		next.Role = *patch.Role
	}
	if patch.Disabled != nil {
		next.Disabled = *patch.Disabled
	}
	// 保护：不能把最后一个可用管理员降级或禁用
	if (next.Role != roleAdmin || next.Disabled) && s.activeAdminsLocked(email) == 0 {
		return PublicUser{}, errors.New("系统至少需要保留一名启用中的管理员")
	}
	if patch.Password != nil && *patch.Password != "" {
		if len(*patch.Password) < 6 {
			return PublicUser{}, errors.New("新密码长度至少为 6 位")
		}
		hash, err := hashPassword(*patch.Password)
		if err != nil {
			return PublicUser{}, err
		}
		next.PasswordHash = hash
	}
	next.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	disabledInt := 0
	if next.Disabled {
		disabledInt = 1
	}
	_, err := s.db.Exec(
		`UPDATE users SET display_name = ?, role = ?, disabled = ?, password_hash = ?, updated_at = ? WHERE email = ?`,
		next.DisplayName, next.Role, disabledInt, next.PasswordHash, next.UpdatedAt, email,
	)
	if err != nil {
		return PublicUser{}, err
	}
	return next.public(), nil
}

func (s *userStore) changePassword(email, oldPassword, newPassword string) error {
	email = normalizeEmail(email)
	if len(newPassword) < 6 {
		return errors.New("新密码长度至少为 6 位")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.getLocked(email)
	if !ok || u.Disabled {
		return errors.New("账号不可用")
	}
	if !verifyPassword(u.PasswordHash, oldPassword) {
		return errors.New("当前密码不正确")
	}
	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.Exec(
		`UPDATE users SET password_hash = ?, updated_at = ? WHERE email = ?`,
		hash, now, email,
	)
	return err
}

func (s *userStore) remove(actor, target string) error {
	actor = normalizeEmail(actor)
	target = normalizeEmail(target)
	if actor == target {
		return errors.New("不能删除当前登录的账号")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.getLocked(target)
	if !ok {
		return errors.New("用户不存在")
	}
	if u.Role == roleAdmin && !u.Disabled && s.activeAdminsLocked(target) == 0 {
		return errors.New("系统至少需要保留一名启用中的管理员")
	}
	_, err := s.db.Exec(`DELETE FROM users WHERE email = ?`, target)
	return err
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, 100_000, 32)
	if err != nil {
		return "", err
	}
	return "pbkdf2$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(dk), nil
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "pbkdf2" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, 100_000, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
