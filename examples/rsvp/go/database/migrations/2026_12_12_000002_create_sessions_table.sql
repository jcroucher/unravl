-- up
CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    payload JSONB NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    last_activity TIMESTAMP(0) NOT NULL
);
CREATE INDEX sessions_last_activity_index ON sessions (last_activity);
-- down
DROP TABLE sessions;
