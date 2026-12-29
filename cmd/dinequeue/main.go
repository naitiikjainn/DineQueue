package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/naitiikjainn/DineQueue/internal/api"
	"github.com/naitiikjainn/DineQueue/internal/queue"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("set DATABASE_URL to a PostgreSQL connection string")
	}
	addr := os.Getenv("ADDR")
	if port := os.Getenv("PORT"); port != "" {
		addr = ":" + port
	}
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	initCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	cloud := os.Getenv("RAILWAY_ENVIRONMENT_ID") != ""
	demo := cloud || os.Getenv("DEMO_MODE") == "true"
	if demo {
		cfg.MaxConns = 6
		cfg.MaxConnIdleTime = 60 * time.Second
		cfg.HealthCheckPeriod = 30 * time.Second
	}
	db, err := pgxpool.NewWithConfig(initCtx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	store, err := queue.New(initCtx, db)
	if err != nil {
		return err
	}
	handler := api.New(store)
	if demo {
		handler = api.NewDemo(store, cloud)
	}
	srv := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
	}
	done := make(chan error, 1)
	go func() {
		log.Printf("DineQueue listening on %s", addr)
		done <- srv.ListenAndServe()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
