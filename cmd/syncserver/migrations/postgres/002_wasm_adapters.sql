-- 002 wasm_adapters (Postgres): same shapes as migrations/sqlite/002_wasm_adapters.sql,
-- with Postgres syntax (BIGSERIAL/BIGINT/TIMESTAMPTZ) as used in 001_baseline.sql.
-- Keep version numbers in step with migrations/sqlite/.

ALTER TABLE users ADD COLUMN IF NOT EXISTS wasm_quota BIGINT NOT NULL DEFAULT 3;

CREATE TABLE IF NOT EXISTS wasm_adapters (
	id          BIGSERIAL PRIMARY KEY,
	user_id     BIGINT NOT NULL REFERENCES users(id),
	path        TEXT NOT NULL,
	size_bytes  BIGINT NOT NULL,
	name        TEXT,
	description TEXT,
	author      TEXT,
	version     TEXT,
	tags        TEXT,
	is_public   BOOLEAN NOT NULL DEFAULT false,
	slug        TEXT UNIQUE,
	created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS wasm_share_history (
	id          BIGSERIAL PRIMARY KEY,
	user_id     BIGINT NOT NULL REFERENCES users(id),
	adapter_id  BIGINT NOT NULL REFERENCES wasm_adapters(id),
	slug        TEXT NOT NULL,
	shared_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
	unshared_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS wasm_stars (
	user_id    BIGINT NOT NULL REFERENCES users(id),
	adapter_id BIGINT NOT NULL REFERENCES wasm_adapters(id),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, adapter_id)
);
CREATE INDEX IF NOT EXISTS idx_wasm_stars_adapter ON wasm_stars(adapter_id);
