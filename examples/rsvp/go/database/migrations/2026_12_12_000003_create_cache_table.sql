-- up
CREATE TABLE cache (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL,
    expires_at TIMESTAMP(0) NOT NULL
);
-- down
DROP TABLE cache;
