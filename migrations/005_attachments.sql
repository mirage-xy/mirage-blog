-- 005_attachments.sql · 附件只留表。本期不实现上传和下载。
-- 宿主用 owner_key 存复合键：sections 的主键是 slug，没有数字 id 可存。

CREATE TABLE attachments (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_type   TEXT    NOT NULL,
    owner_key    TEXT    NOT NULL,
    filename     TEXT    NOT NULL,
    stored_name  TEXT    NOT NULL,
    mime         TEXT    NOT NULL DEFAULT 'application/octet-stream',
    size         INTEGER NOT NULL,
    sha256       TEXT    NOT NULL,
    visibility   TEXT    NOT NULL DEFAULT 'public',
    uploaded_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   INTEGER NOT NULL,
    CHECK (owner_type IN ('post', 'section'))
);

CREATE INDEX idx_attach_owner ON attachments(owner_type, owner_key);
