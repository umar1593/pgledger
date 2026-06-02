package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TransferParams struct {
	FromAccountID int64
	ToAccountID   int64
	Amount        int64 // в копейках, всегда положительное
}

// Transfer выполняет перевод между счетами в рамках одной транзакции.
// При конфликте сериализации повторяет попытку до maxRetries раз.
func Transfer(ctx context.Context, pool *pgxpool.Pool, p TransferParams) error {
	if p.Amount <= 0 {
		return fmt.Errorf("amount must be positive, got %d", p.Amount)
	}
	if p.FromAccountID == p.ToAccountID {
		return errors.New("cannot transfer to the same account")
	}

	const maxRetries = 5

	for attempt := 0; attempt < maxRetries; attempt++ {
		err := runTransfer(ctx, pool, p)
		if err == nil {
			return nil
		}

		// Postgres возвращает код "40001" при serialization failure.
		// Это не баг — это нормальная ситуация при Serializable изоляции:
		// база обнаружила конфликт и откатила транзакцию, чтобы сохранить
		// консистентность. Правильная реакция — повторить, а не падать.
		if isSerializationFailure(err) {
			continue
		}

		return err
	}

	return fmt.Errorf("transfer failed after %d attempts due to serialization conflicts", maxRetries)
}

func runTransfer(ctx context.Context, pool *pgxpool.Pool, p TransferParams) error {
	// Начинаем транзакцию с уровнем изоляции Serializable.
	//
	// Почему не ReadCommitted (дефолт)?
	// При ReadCommitted возможна аномалия write skew: два параллельных
	// перевода читают баланс одновременно, оба видят достаточно средств,
	// оба списывают — итого баланс уходит в минус.
	// Serializable исключает эту аномалию: база отслеживает зависимости
	// между транзакциями и откатывает ту, которая нарушила бы консистентность.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.Serializable,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	// Если функция завершится с ошибкой — откатываем.
	// Если дойдём до Commit — Rollback после успешного Commit — no-op.
	defer tx.Rollback(ctx)

	// Создаём заголовок операции
	var txID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO transactions (description) VALUES ($1) RETURNING id`,
		"transfer",
	).Scan(&txID)
	if err != nil {
		return fmt.Errorf("insert transaction: %w", err)
	}

	// Вставляем две проводки: списание и зачисление.
	// Триггер проверит нулевую сумму на COMMIT.
	_, err = tx.Exec(ctx,
		`INSERT INTO entries (transaction_id, account_id, amount) VALUES ($1, $2, $3), ($1, $4, $5)`,
		txID,
		p.FromAccountID, -p.Amount,
		p.ToAccountID, p.Amount,
	)
	if err != nil {
		return fmt.Errorf("insert entries: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001"
	}
	return false
}
