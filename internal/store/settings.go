package store

import (
	"context"
	"fmt"
)

// Settings 读出全部站点设置。缺键由调用方用默认值补，这里不发明内容。
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.readDB.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan setting: %w", err)
		}
		out[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate settings: %w", err)
	}
	return out, nil
}

// SetSetting 写入一个键。已存在就覆盖，设置页就是这样改的。
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value)
	if err != nil {
		return fmt.Errorf("set setting %s: %w", key, err)
	}
	return nil
}

// SetSettingIfMissing 只在键不存在时写入。seed 重跑不能把站长改过的设置盖掉。
func (s *Store) SetSettingIfMissing(ctx context.Context, key, value string) error {
	_, err := s.writeDB.ExecContext(ctx,
		"INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING",
		key, value)
	if err != nil {
		return fmt.Errorf("set default setting %s: %w", key, err)
	}
	return nil
}
