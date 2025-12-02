package server

import (
	"context"
	"fmt"

	"github.com/gorilla/mux"
	"github.com/jmoiron/sqlx"

	"github.com/example/iap-backend/internal/config"
	"github.com/example/iap-backend/internal/handlers"
	"github.com/example/iap-backend/internal/verify"
)

type Server struct {
	Router *mux.Router
}

func New(ctx context.Context, cfg *config.Config) (*Server, error) {
	db, err := sqlx.ConnectContext(ctx, "postgres", cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("db connect: %w", err)
	}

	v := verify.NewVerifier(cfg)
	h := handlers.New(db, v)

	r := mux.NewRouter()
	r.HandleFunc("/iap/products", h.CreateProduct).Methods("POST")
	r.HandleFunc("/iap/products", h.ListProducts).Methods("GET")
	r.HandleFunc("/iap/products/{id}", h.UpdateProduct).Methods("PUT")
	r.HandleFunc("/iap/products/{id}", h.DeleteProduct).Methods("DELETE")

	r.HandleFunc("/iap/verify", h.VerifyPurchase).Methods("POST")

	// App Store Server Notifications (v2) endpoint
	r.HandleFunc("/iap/apple/notifications", h.AppleNotification).Methods("POST")
	r.HandleFunc("/iap/google/notifications", h.GoogleNotification).Methods("POST")

	return &Server{Router: r}, nil
}
