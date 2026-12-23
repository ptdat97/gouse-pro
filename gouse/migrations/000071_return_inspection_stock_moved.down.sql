DROP INDEX IF EXISTS return_line_awaiting_stock_move;
ALTER TABLE return_line
    DROP CONSTRAINT IF EXISTS return_line_moved_needs_inspection,
    DROP COLUMN IF EXISTS stock_moved_at;
