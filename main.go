package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"project/internal/config"
	"project/internal/database"
	"project/internal/routes"
	"project/internal/worker"

	"github.com/gofiber/fiber/v2"
)

func main() {
	cfg := config.Load()
	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("Startup failed: %v", err)
	}

	app := fiber.New(fiber.Config{
		AppName: "CareQueue Multi-Tenant Healthcare API",
	})

	routes.Setup(app, db, cfg)

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	go worker.StartOutboxWorker(workerCtx, db, cfg)

	go func() {
		log.Printf("Listening on %s", cfg.Port)
		if err := app.Listen(cfg.Port); err != nil {
			log.Printf("Server stopped: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	cancelWorker()
	if err := app.ShutdownWithTimeout(5 * time.Second); err != nil {
		log.Printf("Shutdown error: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
