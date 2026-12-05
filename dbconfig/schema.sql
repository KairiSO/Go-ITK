CREATE TABLE IF NOT EXISTS public.wallets (
    id          UUID PRIMARY KEY,
    balance     BIGINT NOT NULL DEFAULT 0
);