package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/heygen-studio/heygenstudio/internal/config"
	"github.com/heygen-studio/heygenstudio/internal/heygen"
	"github.com/heygen-studio/heygenstudio/internal/server"
	"github.com/heygen-studio/heygenstudio/internal/service"
	"github.com/heygen-studio/heygenstudio/internal/store"
)

func main() {
	cfg := config.Load()

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	var client heygen.Client
	switch strings.ToLower(strings.TrimSpace(cfg.ProviderMode)) {
	case "http", "live", "heygen":
		h := heygen.NewHTTP()
		// Pure model generation; default provider is seedance_pro (SD2 path).
		client = h
		log.Printf("provider mode: http (pure model GenerateVideoNode, default seedance_pro)")
	default:
		client = heygen.NewMock()
		log.Printf("provider mode: mock")
	}

	pool := service.NewHeyGenPool(st, client)
	go syncQuotaLoop(pool)

	srv, err := server.New(cfg, st, pool)
	if err != nil {
		log.Fatalf("server config: %v", err)
	}

	addr := cfg.Addr()
	log.Printf("heygenstudio listening on %s", addr)
	log.Printf("admin: http://%s/admin  health: http://%s/health", addr, addr)
	if err := srv.Run(addr); err != nil {
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	}
}

func syncQuotaLoop(pool *service.HeyGenPool) {
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		n, err := pool.RefreshAccountBalances(ctx)
		if err != nil {
			log.Printf("quota sync error: %v", err)
			return
		}
		log.Printf("quota sync updated=%d", n)
	}
	time.Sleep(2 * time.Second)
	run()
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for range t.C {
		run()
	}
}
