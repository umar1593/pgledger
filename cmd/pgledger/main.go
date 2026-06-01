package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://pgledger:pgledger@localhost:5432/pgledger"
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("failed to create pool: %v", err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		log.Fatalf("db unreachable: %v", err)
	}

	var version string
	if err := pool.QueryRow(ctx, "SELECT version()").Scan(&version); err != nil {
		log.Fatalf("query failed: %v", err)
	}
	fmt.Printf("connected: %s\n", version)

	var n int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM accounts").Scan(&n); err != nil {
		log.Fatalf("accounts query failed: %v", err)
	}
	fmt.Printf("accounts: %d\n", n)
}
