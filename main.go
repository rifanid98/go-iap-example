package main

import (
	"context"
	"log"
	"net/http"

	"github.com/example/iap-backend/internal/config"
	"github.com/example/iap-backend/internal/server"
)

func main() {
	ctx := context.Background()
	cfg := config.LoadFromEnv()

	srv, err := server.New(ctx, cfg)
	if err != nil {
		log.Fatalf("failed to create server: %v", err)
	}

	log.Printf("listening on %s", cfg.BindAddr)
	if err := http.ListenAndServe(cfg.BindAddr, srv.Router); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
