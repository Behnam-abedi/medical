-- +goose Up

CREATE TABLE IF NOT EXISTS network_proxy_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled INTEGER NOT NULL DEFAULT 0,
    protocol TEXT NOT NULL DEFAULT 'http' CHECK (protocol IN ('http', 'socks5')),
    host TEXT NOT NULL DEFAULT '127.0.0.1',
    port INTEGER NOT NULL DEFAULT 10809,
    username TEXT NOT NULL DEFAULT '',
    password TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

INSERT OR IGNORE INTO network_proxy_settings (id) VALUES (1);

-- +goose Down

DROP TABLE IF EXISTS network_proxy_settings;