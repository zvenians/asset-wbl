package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zvenians/asset-wbl/backend/internal/worker"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL required")
	}
	db, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = worker.Run(ctx, db)
		if err == nil {
			err = worker.SendPending(ctx, db)
		}
		cancel()
		if err != nil {
			log.Printf("worker: %v", err)
		}
		time.Sleep(time.Minute)
	}
}
