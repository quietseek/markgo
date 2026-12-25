package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	sessionCookieName = "markgo_session"
	sessionTTL        = 7 * 24 * time.Hour
)

type authManager struct {
	users  *userStore
	secret []byte
}

func newAuthManager(users *userStore, secretSeed string) *authManager {
	a := &authManager{users: users}
	if strings.TrimSpace(secretSeed) != "" {
		sum := sha256.Sum256([]byte("markgo-auth:" + secretSeed))
		a.secret = sum[:]
	} else {
		a.secret = make([]byte, 32)
		_, _ = rand.Read(a.secret)
	}
	return a
}

func (a *authManager) enabled() bool {
	return a.users != nil && a.users.hasUsers()
}

func (a *authManager) signToken(user string, exp int64) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(user + "|" + strconv.FormatInt(exp, 10)))
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

func (a *authManager) verifyToken(token string) (string, bool) {
	payload, sig, ok := strings.Cut(token, ".")
	if !ok || payload == "" || sig == "" {
		return "", false
	}
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	user, expStr, ok := strings.Cut(string(raw), "|")
	if !ok {
		return "", false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", false
	}
	return user, true
}

func (a *authManager) currentUser(r *http.Request) (PublicUser, bool) {
	if !a.enabled() {
		return PublicUser{Email: "anonymous", DisplayName: "免登模式", Role: roleAdmin}, true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return PublicUser{}, false
	}
	email, ok := a.verifyToken(c.Value)
	if !ok {
		return PublicUser{}, false
	}
	u, exists := a.users.get(email)
	if !exists || u.Disabled {
		return PublicUser{}, false
	}
	return u.public(), true
}

func (a *authManager) setSessionCookie(w http.ResponseWriter, r *http.Request, username string) {
	exp := time.Now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    a.signToken(username, exp.Unix()),
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	})
}

func (a *authManager) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := a.currentUser(r); !ok {
			log.Printf("[AUTH] 401 unauthorized method=%s path=%s ip=%s", r.Method, r.URL.Path, clientIP(r))
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "未登录或登录已过期"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *authManager) handleStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := a.currentUser(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"authEnabled":   a.enabled(),
		"authenticated": ok,
		"email":         u.Email,
		"user":          u.Email,
		"displayName":   u.DisplayName,
		"role":          u.Role,
	})
}

func (a *authManager) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Email    string `json:"email"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
		return
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		email = strings.TrimSpace(req.Username)
	}
	u, ok := a.users.authenticate(email, req.Password)
	if !ok {
		log.Printf("[AUTH] login failed email=%q ip=%s", email, clientIP(r))
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "邮箱或密码错误（或账号已被禁用）"})
		return
	}
	a.setSessionCookie(w, r, u.Email)
	log.Printf("[AUTH] login ok email=%s role=%s ip=%s", u.Email, u.Role, clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"email":       u.Email,
		"user":        u.Email,
		"displayName": u.DisplayName,
		"role":        u.Role,
	})
}

func (a *authManager) handleLogout(w http.ResponseWriter, r *http.Request) {
	if u, ok := a.currentUser(r); ok {
		log.Printf("[AUTH] logout email=%s ip=%s", u.Email, clientIP(r))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleUsers 提供团队成员管理 REST API：
// GET    /api/users                 列出所有用户（管理员）
// POST   /api/users                 创建用户（管理员；若尚未启用鉴权则创建首个管理员并自动登录）
// POST   /api/users/me/password     修改当前登录用户密码
// PATCH  /api/users/{username}      修改用户信息/角色/禁用状态/重置密码（管理员）
// DELETE /api/users/{username}      删除用户（管理员）
func (a *authManager) handleUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.currentUser(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "未登录"})
		return
	}

	sub := strings.TrimPrefix(r.URL.Path, "/api/users")
	sub = strings.TrimPrefix(sub, "/")

	if sub == "me/password" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !a.enabled() {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "当前未启用账号鉴权"})
			return
		}
		var req struct {
			OldPassword string `json:"oldPassword"`
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		if err := a.users.changePassword(actor.Email, req.OldPassword, req.NewPassword); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}

	if actor.Role != roleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "仅管理员可执行此操作"})
		return
	}

	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "users": a.users.list()})
		case http.MethodPost:
			wasEnabled := a.enabled()
			var req struct {
				Email       string `json:"email"`
				Username    string `json:"username"`
				DisplayName string `json:"displayName"`
				Password    string `json:"password"`
				Role        string `json:"role"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
				return
			}
			email := strings.TrimSpace(req.Email)
			if email == "" {
				email = strings.TrimSpace(req.Username)
			}
			u, err := a.users.create(email, req.DisplayName, req.Password, req.Role)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			if !wasEnabled {
				a.setSessionCookie(w, r, u.Email)
			}
			log.Printf("[AUTH] user created actor=%s email=%s role=%s", actor.Email, u.Email, u.Role)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": u})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	target := sub
	switch r.Method {
	case http.MethodPatch:
		var patch userPatch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		u, err := a.users.update(target, patch)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": u})
	case http.MethodDelete:
		if err := a.users.remove(actor.Email, target); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		log.Printf("[AUTH] user deleted actor=%s email=%s", actor.Email, target)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
