package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/umar/pgledger/internal/storage"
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
	fmt.Println("connected")

	// Создаём два счёта для теста
	var aliceID, bobID int64
	err = pool.QueryRow(ctx,
		`INSERT INTO accounts (name) VALUES ('Alice') RETURNING id`,
	).Scan(&aliceID)
	if err != nil {
		log.Fatalf("create alice: %v", err)
	}

	err = pool.QueryRow(ctx,
		`INSERT INTO accounts (name) VALUES ('Bob') RETURNING id`,
	).Scan(&bobID)
	if err != nil {
		log.Fatalf("create bob: %v", err)
	}
	fmt.Printf("created accounts: alice=%d bob=%d\n", aliceID, bobID)

	// Переводим 500 рублей (50000 копеек) от Alice к Bob
	err = storage.Transfer(ctx, pool, storage.TransferParams{
		FromAccountID: aliceID,
		ToAccountID:   bobID,
		Amount:        50000,
	})
	if err != nil {
		log.Fatalf("transfer failed: %v", err)
	}
	fmt.Println("transfer ok")

	// Проверяем что появилось в базе
	rows, err := pool.Query(ctx,
		`SELECT e.id, a.name, e.amount, e.transaction_id
		 FROM entries e
		 JOIN accounts a ON a.id = e.account_id
		 ORDER BY e.id`,
	)
	if err != nil {
		log.Fatalf("query entries: %v", err)
	}
	defer rows.Close()

	fmt.Println("\nentries:")
	for rows.Next() {
		var id, txID int64
		var name string
		var amount int64
		if err := rows.Scan(&id, &name, &amount, &txID); err != nil {
			log.Fatalf("scan: %v", err)
		}
		fmt.Printf("  id=%d account=%-6s amount=%+d (tx=%d)\n", id, name, amount, txID)
	}
}
