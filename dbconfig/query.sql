-- name: GetWallet :one
SELECT id, balance FROM public.wallets WHERE id = $1;

-- name: UpdateWalletBalance :exec
UPDATE public.wallets
SET balance = $2
WHERE id = $1;