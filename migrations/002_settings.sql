-- 002_settings.sql · 站点设置。键的初始值由 cmd/seed 写入，迁移只建表。

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
