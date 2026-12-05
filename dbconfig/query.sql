-- name: GetWallet :one
SELECT id, balance FROM public.wallets WHERE id = $1;

-- name: ListWallets :many
SELECT id, balance FROM public.wallets ORDER BY id;

-- name: DepositWallet :one
UPDATE public.wallets
SET balance = balance + $2
WHERE id = $1
RETURNING id, balance;

-- name: WithdrawWallet :one
UPDATE public.wallets
SET balance = balance - $2
WHERE id = $1 AND balance >= $2
RETURNING id, balance;