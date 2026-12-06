package store

import (
	"context"
	"fmt"

	"mirage/internal/model"
)

// UpsertSection 按 slug 插入或更新板块。slug 是主键，改名不走这里。
func (s *Store) UpsertSection(ctx context.Context, sec model.Section) error {
	inNav := 0
	if sec.InNav {
		inNav = 1
	}
	_, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO sections
		 (slug, title, icon, summary, color, intro_md, cover, visibility, in_nav, count_label, sort_order, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(slug) DO UPDATE SET
		    title = excluded.title,
		    icon = excluded.icon,
		    summary = excluded.summary,
		    color = excluded.color,
		    intro_md = excluded.intro_md,
		    cover = excluded.cover,
		    visibility = excluded.visibility,
		    in_nav = excluded.in_nav,
		    count_label = excluded.count_label,
		    sort_order = excluded.sort_order,
		    updated_at = excluded.updated_at`,
		sec.Slug, sec.Title, sec.Icon, sec.Summary, sec.Color, sec.IntroMD, sec.Cover,
		sec.Visibility, inNav, sec.CountLabel, sec.SortOrder, sec.CreatedAt, sec.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert section: %w", err)
	}
	return nil
}
