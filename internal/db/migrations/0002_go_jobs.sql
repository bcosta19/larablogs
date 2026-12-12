-- Background jobs of the Go app. Laravel's "jobs" table holds PHP-serialized payloads and is
-- left untouched so the PHP stack can still be started for a rollback.
CREATE TABLE go_jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    payload TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at INTEGER NOT NULL,
    reserved_until INTEGER,
    created_at INTEGER NOT NULL
);
CREATE INDEX go_jobs_available_index ON go_jobs (available_at);
