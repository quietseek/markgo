package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	roleAdmin  = "admin"
	roleMember = "member"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{2,32}$`)

type storedUser struct {
	Username     string `json:"username"`
	DisplayName  string `json:"displayName,omitempty"`
	Role         string `json:"role"`
	Disabled     bool   `json:"disabled,omitempty"`
	PasswordHash string `json:"passwordHash"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// PublicUser 返回给前端的用户视图（不包含密码哈希）
type PublicUser struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName,omitempty"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

func (u storedUser) public() PublicUser {
	return PublicUser{
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Disabled:    u.Disabled,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

type userStore struct {
	mu    sync.RWMutex
	file  string
	users map[string]storedUser
}

func newUserStore(dataDir string) (*userStore, error) {
	s := &userStore{
		file:  filepath.Join(dataDir, "users.json"),
		users: make(map[string]storedUser),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *userStore) load() error {
	raw, err := os.ReadFile(s.file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var list []storedUser
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	for _, u := range list {
		if u.Username == "" {
			continue
		}
		if u.Role != roleAdmin {
			u.Role = roleMember
		}
		s.users[u.Username] = u
	}
	return nil
}

func (s *userStore) saveLocked() error {
	list := make([]storedUser, 0, len(s.users))
	for _, u := range s.users {
		list = append(list, u)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Role != list[j].Role {
			return list[i].Role == roleAdmin
		}
		return list[i].Username < list[j].Username
	})
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o700); err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

// bootstrapFromEnv 仅在尚未初始化任何用户时，从环境变量导入初始管理员或团队成员
func (s *userStore) bootstrapFromEnv(adminUser, adminPass, singlePass, legacyUsers string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.users) > 0 {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	added := false

	add := func(username, displayName, password, role string) error {
		username = strings.TrimSpace(username)
		if !usernameRe.MatchString(username) || password == "" {
			return nil
		}
		hash, err := hashPassword(password)
		if err != nil {
			return err
		}
		s.users[username] = storedUser{
			Username:     username,
			DisplayName:  strings.TrimSpace(displayName),
			Role:         role,
			PasswordHash: hash,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		added = true
		return nil
	}

	if adminPass == "" && singlePass != "" {
		adminPass = singlePass
	}
	if adminPass != "" {
		if adminUser == "" {
			adminUser = "admin"
		}
		if err := add(adminUser, "管理员", adminPass, roleAdmin); err != nil {
			return err
		}
	}

	first := !added
	for _, pair := range strings.Split(legacyUsers, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		u, p, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		role := roleMember
		if first {
			role = roleAdmin
			first = false
		}
		if err := add(u, u, strings.TrimSpace(p), role); err != nil {
			return err
		}
	}

	if added {
		return s.saveLocked()
	}
	return nil
}

func (s *userStore) hasUsers() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users) > 0
}

func (s *userStore) get(username string) (storedUser, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[username]
	return u, ok
}

func (s *userStore) list() []PublicUser {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PublicUser, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u.public())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Role != out[j].Role {
			return out[i].Role == roleAdmin
		}
		return out[i].Username < out[j].Username
	})
	return out
}

func (s *userStore) authenticate(username, password string) (PublicUser, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	username = strings.TrimSpace(username)
	// 单用户便捷登录：若未填用户名且系统里只有一个启用中的账号，自动匹配该账号
	if username == "" {
		var only *storedUser
		for _, u := range s.users {
			if u.Disabled {
				continue
			}
			if only != nil {
				return PublicUser{}, false
			}
			cp := u
			only = &cp
		}
		if only == nil {
			return PublicUser{}, false
		}
		if verifyPassword(only.PasswordHash, password) {
			return only.public(), true
		}
		return PublicUser{}, false
	}

	u, ok := s.users[username]
	if !ok || u.Disabled {
		return PublicUser{}, false
	}
	if !verifyPassword(u.PasswordHash, password) {
		return PublicUser{}, false
	}
	return u.public(), true
}

func (s *userStore) create(username, displayName, password, role string) (PublicUser, error) {
	username = strings.TrimSpace(username)
	if !usernameRe.MatchString(username) {
		return PublicUser{}, errors.New("用户名需为 2-32 位字母、数字、点、下划线或短横线")
	}
	if len(password) < 6 {
		return PublicUser{}, errors.New("密码长度至少为 6 位")
	}
	if role != roleAdmin {
		role = roleMember
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[username]; exists {
		return PublicUser{}, fmt.Errorf("用户名 %q 已存在", username)
	}
	// 首个创建的账号强制为管理员
	if len(s.users) == 0 {
		role = roleAdmin
	}
	hash, err := hashPassword(password)
	if err != nil {
		return PublicUser{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	u := storedUser{
		Username:     username,
		DisplayName:  strings.TrimSpace(displayName),
		Role:         role,
		PasswordHash: hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.users[username] = u
	if err := s.saveLocked(); err != nil {
		delete(s.users, username)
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
	n := 0
	for name, u := range s.users {
		if name == exclude {
			continue
		}
		if u.Role == roleAdmin && !u.Disabled {
			n++
		}
	}
	return n
}

func (s *userStore) update(username string, patch userPatch) (PublicUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[username]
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
	if (next.Role != roleAdmin || next.Disabled) && s.activeAdminsLocked(username) == 0 {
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
	s.users[username] = next
	if err := s.saveLocked(); err != nil {
		s.users[username] = u
		return PublicUser{}, err
	}
	return next.public(), nil
}

func (s *userStore) changePassword(username, oldPassword, newPassword string) error {
	if len(newPassword) < 6 {
		return errors.New("新密码长度至少为 6 位")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[username]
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
	prev := u
	u.PasswordHash = hash
	u.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.users[username] = u
	if err := s.saveLocked(); err != nil {
		s.users[username] = prev
		return err
	}
	return nil
}

func (s *userStore) remove(actor, target string) error {
	if actor == target {
		return errors.New("不能删除当前登录的账号")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[target]
	if !ok {
		return errors.New("用户不存在")
	}
	if u.Role == roleAdmin && !u.Disabled && s.activeAdminsLocked(target) == 0 {
		return errors.New("系统至少需要保留一名启用中的管理员")
	}
	delete(s.users, target)
	if err := s.saveLocked(); err != nil {
		s.users[target] = u
		return err
	}
	return nil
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
