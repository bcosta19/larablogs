-- The Laravel app is gone (2026-12-12), and with it the rollback that needed its own tables:
-- queue, cache, sessions, password resets and its migration log. The domain tables stay.
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS job_batches;
DROP TABLE IF EXISTS failed_jobs;
DROP TABLE IF EXISTS cache;
DROP TABLE IF EXISTS cache_locks;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS migrations;
