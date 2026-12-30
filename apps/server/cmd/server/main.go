package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/database"
	"food4agent/apps/server/internal/httpapi"
	"food4agent/apps/server/internal/store"
	webassets "food4agent/apps/server/web"
)

var listenAddr = "127.0.0.1:8888"

func main() {
	check := flag.Bool("check-config", false, "只读检查已部署的数据库和密钥")
	initOnly := flag.Bool("init", false, "初始化数据库与后台账号后退出")
	flag.Parse()
	cfg, err := config.Load(listenAddr)
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}

	if *check {
		db, err := database.OpenReadOnly(cfg.DatabasePath)
		if err != nil {
			log.Fatalf("无法只读打开生产数据库: %v", err)
		}
		defer database.Close(db)
		if err := store.CheckEncryptionKey(db, cfg.EncryptionKey); err != nil {
			log.Fatal(err)
		}
		log.Println("配置和现有凭据检查完成")
		return
	}

	webFS, err := fs.Sub(webassets.Assets, "dist")
	if err != nil {
		log.Fatalf("读取前端资源失败: %v", err)
	}

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer func() {
		if err := database.Close(db); err != nil {
			log.Printf("关闭数据库失败: %v", err)
		}
	}()
	if err := store.CheckEncryptionKey(db, cfg.EncryptionKey); err != nil {
		log.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatalf("迁移数据库失败: %v", err)
	}
	hash, initial, err := store.InitAdmin(db, cfg.EncryptionKey)
	if err != nil {
		log.Fatalf("后台初始化失败: %v", err)
	}
	cfg.AdminPasswordHash = hash
	if initial != "" {
		fmt.Printf("后台账号 admin，首次生成的密码为 %s，请妥善保存。\n", initial)
	}
	if *initOnly {
		return
	}
	log.Printf("数据库已连接")
	if err := store.Observe(db, time.Now().UTC(), false); err != nil {
		log.Fatal(err)
	}
	observeCtx, stopObserving := context.WithCancel(context.Background())
	defer stopObserving()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-observeCtx.Done():
				return
			case t := <-ticker.C:
				if err := store.Observe(db, t.UTC(), false); err != nil {
					log.Printf("运营统计心跳失败: %v", err)
				}
			}
		}
	}()

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(cfg, db, webFS),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("server 已启动，监听 %s", cfg.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务异常退出: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("关闭服务失败: %v", err)
	}
}
