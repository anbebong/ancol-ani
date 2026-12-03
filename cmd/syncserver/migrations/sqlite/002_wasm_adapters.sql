ALTER TABLE users ADD COLUMN wasm_quota INTEGER NOT NULL DEFAULT 3;

CREATE TABLE IF NOT EXISTS wasm_adapters (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL REFERENCES users(id),
	path        TEXT NOT NULL,
	size_bytes  INTEGER NOT NULL,
	name        TEXT,
	description TEXT,
	author      TEXT,
	version     TEXT,
	tags        TEXT,
	is_public   INTEGER NOT NULL DEFAULT 0,
	slug        TEXT UNIQUE,
	created_at  TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS wasm_share_history (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL REFERENCES users(id),
	adapter_id  INTEGER NOT NULL REFERENCES wasm_adapters(id),
	slug        TEXT NOT NULL,
	shared_at   TEXT NOT NULL DEFAULT (datetime('now')),
	unshared_at TEXT
);
CREATE TABLE IF NOT EXISTS wasm_stars (
	user_id    INTEGER NOT NULL REFERENCES users(id),
	adapter_id INTEGER NOT NULL REFERENCES wasm_adapters(id),
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (user_id, adapter_id)
);
CREATE INDEX IF NOT EXISTS idx_wasm_stars_adapter ON wasm_stars(adapter_id);
