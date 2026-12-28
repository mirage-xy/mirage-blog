-- 003_section_pages.sql · 板块子页面。板块主键是 slug，所以这里用 slug 关联。

CREATE TABLE section_pages (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    section     TEXT    NOT NULL REFERENCES sections(slug) ON DELETE CASCADE,
    slug        TEXT    NOT NULL,
    title       TEXT    NOT NULL,
    icon        TEXT    NOT NULL DEFAULT '📄',
    summary     TEXT    NOT NULL DEFAULT '',
    body_md     TEXT    NOT NULL DEFAULT '',
    visibility  TEXT    NOT NULL DEFAULT 'public',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    UNIQUE(section, slug)
);
