package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zvenians/asset-wbl/backend/internal/worker"
)

func main() {
	once := flag.Bool("once", false, "Process one scheduled run and exit")
	flag.Parse()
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
			if *once {
				log.Fatal(err)
			}
			log.Printf("worker: %v", err)
		}
		if *once {
			return
		}
		time.Sleep(time.Minute)
	}
}
