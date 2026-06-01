CREATE TABLE accounts (
    id         BIGSERIAL    PRIMARY KEY,
    name       TEXT         NOT NULL,
    currency   CHAR(3)      NOT NULL DEFAULT 'RUB',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE TABLE transactions (
    id          BIGSERIAL    PRIMARY KEY,
    description TEXT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- amount in minor units (kopecks), negative = debit, positive = credit
CREATE TABLE entries (
    id             BIGSERIAL    PRIMARY KEY,
    transaction_id BIGINT       NOT NULL REFERENCES transactions(id),
    account_id     BIGINT       NOT NULL REFERENCES accounts(id),
    amount         BIGINT       NOT NULL,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_entries_account_id     ON entries(account_id);
CREATE INDEX idx_entries_transaction_id ON entries(transaction_id);
CREATE INDEX idx_entries_created_at_brin ON entries USING BRIN(created_at);

-- enforce zero-sum invariant per transaction at commit time
CREATE OR REPLACE FUNCTION check_transaction_balance()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF (SELECT COALESCE(SUM(amount), 1) FROM entries WHERE transaction_id = NEW.transaction_id) <> 0 THEN
        RAISE EXCEPTION 'transaction % is unbalanced', NEW.transaction_id;
    END IF;
    RETURN NEW;
END;
$$;

CREATE CONSTRAINT TRIGGER trg_check_balance
    AFTER INSERT OR UPDATE ON entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION check_transaction_balance();
