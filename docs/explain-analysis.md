# EXPLAIN ANALYZE: Index Scan vs Seq Scan

Таблица `entries`: 1,000,000 строк.

## С индексом idx_entries_transaction_id

```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT e.id, e.amount, e.created_at FROM entries e WHERE e.transaction_id = 42;
```

- Index Scan
- Прочитано страниц: 4 (все из кэша)
- Время: **0.12ms**

## Без индекса (после DROP INDEX)

- Parallel Seq Scan, 2 воркера
- Прочитано страниц: 8334
- Каждый воркер прошёл 333,333 строк ради 1 результата
- Время: **39.75ms**

## Вывод

Разница в 330 раз. Без индекса база читает всю таблицу целиком.