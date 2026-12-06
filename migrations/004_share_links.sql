-- 004_share_links.sql · 分享链接。
-- 说明文档第 4.1 节的建表语句没有 revoked，但第 5.4 节的列表要能看出作废。
-- 作废不删行，所以这一列放在建表时，默认 0。

CREATE TABLE share_links (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    token         TEXT    NOT NULL UNIQUE,
    target_type   TEXT    NOT NULL,
    target_key    TEXT    NOT NULL,
    password_hash TEXT,
    expires_at    INTEGER,
    max_visits    INTEGER,
    visit_count   INTEGER NOT NULL DEFAULT 0,
    created_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at    INTEGER NOT NULL,
    revoked       INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_share_token ON share_links(token);
