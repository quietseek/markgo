package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/quietseek/markgo/internal/settings"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := envOr("MARKGO_ADDR", ":8080")
	workspace := envOr("MARKGO_WORKSPACE", "/workspace")
	dataDir := envOr("MARKGO_DATA", "/data")
	staticDir := envOr("MARKGO_STATIC", "./frontend/dist")
	adminEmail := envOr("MARKGO_ADMIN_EMAIL", os.Getenv("MARKGO_ADMIN_USER"))
	adminPassword := os.Getenv("MARKGO_ADMIN_PASSWORD")
	password := os.Getenv("MARKGO_PASSWORD")
	legacyUsers := os.Getenv("MARKGO_USERS")
	secretKey := os.Getenv("MARKGO_SECRET_KEY")

	jail, err := newPathJail(workspace, dataDir)
	if err != nil {
		log.Fatalf("初始化目录失败: %v", err)
	}

	appDB, err := openAppDB(jail.dataDir)
	if err != nil {
		log.Fatalf("初始化数据库 data.db 失败: %v", err)
	}
	defer appDB.Close()

	users, err := newUserStore(appDB, jail.dataDir)
	if err != nil {
		log.Fatalf("加载用户库失败: %v", err)
	}
	if err := users.bootstrapFromEnv(adminEmail, adminPassword, password, legacyUsers); err != nil {
		log.Fatalf("初始化默认用户失败: %v", err)
	}

	workspaces, err := newWorkspaceStore(appDB, jail.workspace)
	if err != nil {
		log.Fatalf("加载知识库列表失败: %v", err)
	}

	keyFile := filepath.Join(jail.dataDir, ".master.key")
	secretBox := settings.NewFileOrEnvKeyBox(secretKey, keyFile)
	store := settings.New(jail.dataDir, secretBox)
	auth := newAuthManager(users, secretKey)

	srv := newWebServer(jail, store, auth, workspaces, staticDir)
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("MarkGo Web Server v%s listening on %s (workspace=%s, data=%s, auth=%v)",
			serverVersion, addr, jail.workspace, jail.dataDir, auth.enabled())
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务启动失败: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	log.Println("正在关闭 MarkGo Web Server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	srv.shutdown()
}
