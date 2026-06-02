#!/usr/bin/env python3
"""
Нагрузочный скрипт: создаёт счета и заливает переводы батчами.

Использование:
    pip install psycopg2-binary
    python scripts/seed.py

Переменные окружения:
    DATABASE_URL  — строка подключения (по умолчанию локальный docker-compose)
    ACCOUNTS      — кол-во счетов (по умолчанию 1000)
    TRANSFERS     — кол-во переводов (по умолчанию 500000)
    BATCH_SIZE    — размер батча (по умолчанию 1000)
"""

import os
import random
import time
import psycopg2
from psycopg2.extras import execute_values

DSN = os.getenv("DATABASE_URL", "postgres://pgledger:pgledger@localhost:5432/pgledger")
NUM_ACCOUNTS = int(os.getenv("ACCOUNTS", 1000))
NUM_TRANSFERS = int(os.getenv("TRANSFERS", 500_000))
BATCH_SIZE = int(os.getenv("BATCH_SIZE", 1000))


def create_accounts(cur, n):
    print(f"создаём {n} счетов...")
    data = [(f"account_{i}",) for i in range(n)]
    execute_values(cur, "INSERT INTO accounts (name) VALUES %s RETURNING id", data)
    ids = [row[0] for row in cur.fetchall()]
    print(f"  создано {len(ids)} счетов, id: {ids[0]}–{ids[-1]}")
    return ids


def seed_transfers(cur, account_ids, total, batch_size):
    print(f"заливаем {total:,} переводов батчами по {batch_size}...")
    start = time.time()
    inserted = 0

    while inserted < total:
        size = min(batch_size, total - inserted)

        # Вставляем заголовки транзакций.
        # Важно: page_size=size — весь батч идёт одним INSERT-ом.
        # Если page_size меньше size, execute_values делает несколько INSERT-ов,
        # и cur.fetchall() вернёт ID только из последнего.
        # Мы потеряем большинство ID и не создадим для них проводки.
        tx_data = [("transfer",)] * size
        execute_values(
            cur,
            "INSERT INTO transactions (description) VALUES %s RETURNING id",
            tx_data,
            page_size=size,
        )
        tx_ids = [row[0] for row in cur.fetchall()]

        # Собираем проводки: две строки на каждый перевод (списание и зачисление).
        # Сумма по каждой транзакции = 0: (-amount) + (+amount) = 0.
        entries = []
        for tx_id in tx_ids:
            from_id, to_id = random.sample(account_ids, 2)
            amount = random.randint(100, 100_000)  # от 1 до 1000 рублей в копейках
            entries.append((tx_id, from_id, -amount))
            entries.append((tx_id, to_id, +amount))

        # Вставляем все проводки батча одним INSERT-ом (page_size=len(entries)).
        # Если разбить на несколько INSERT-ов, деferred триггер на COMMIT
        # может увидеть транзакцию с одной проводкой — сумма не ноль → откат.
        execute_values(
            cur,
            "INSERT INTO entries (transaction_id, account_id, amount) VALUES %s",
            entries,
            page_size=len(entries),
        )

        inserted += size
        elapsed = time.time() - start
        rate = inserted / elapsed
        print(f"  {inserted:>8,} / {total:,}  ({rate:,.0f} переводов/сек)")

    print(f"готово за {time.time() - start:.1f}с")


def main():
    conn = psycopg2.connect(DSN)

    # autocommit=False — все операции идут в одной транзакции до явного commit().
    # Это намного быстрее чем autocommit=True, где каждый INSERT — отдельный COMMIT.
    # COMMIT дорогой: база сбрасывает данные на диск (fsync) и подтверждает транзакцию.
    conn.autocommit = False
    cur = conn.cursor()

    try:
        account_ids = create_accounts(cur, NUM_ACCOUNTS)
        conn.commit()

        seed_transfers(cur, account_ids, NUM_TRANSFERS, BATCH_SIZE)
        conn.commit()

        cur.execute("SELECT COUNT(*) FROM accounts")
        print(f"\nсчетов      : {cur.fetchone()[0]:,}")
        cur.execute("SELECT COUNT(*) FROM transactions")
        print(f"транзакций  : {cur.fetchone()[0]:,}")
        cur.execute("SELECT COUNT(*) FROM entries")
        print(f"проводок    : {cur.fetchone()[0]:,}")

    except Exception as e:
        conn.rollback()
        raise e
    finally:
        cur.close()
        conn.close()


if __name__ == "__main__":
    main()
