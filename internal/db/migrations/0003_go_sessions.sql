-- Login sessions of the Go app. The id column stores the SHA-256 of the cookie token.
CREATE TABLE go_sessions (
    id TEXT PRIMARY KEY,
    user_id INTEGER,
    data TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX go_sessions_user_index ON go_sessions (user_id);
CREATE INDEX go_sessions_expires_index ON go_sessions (expires_at);
