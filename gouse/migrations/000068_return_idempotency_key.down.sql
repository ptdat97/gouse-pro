DROP INDEX IF EXISTS return_request_idempotency_idx;
ALTER TABLE return_request DROP COLUMN IF EXISTS idempotency_key;
