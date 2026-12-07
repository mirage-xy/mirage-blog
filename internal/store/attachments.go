package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mirage/internal/model"
)

// ListAttachments 按宿主列出附件。本期没有上传入口，方法留给以后和测试用。
func (s *Store) ListAttachments(ctx context.Context, ownerType, ownerKey string) ([]model.Attachment, error) {
	rows, err := s.readDB.QueryContext(ctx,
		"SELECT "+attachmentColumns+" FROM attachments WHERE owner_type = ? AND owner_key = ? ORDER BY id",
		ownerType, ownerKey)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()
	var items []model.Attachment
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate attachments: %w", err)
	}
	return items, nil
}

// InsertAttachment 写入附件元数据。磁盘文件不在这里管。
func (s *Store) InsertAttachment(ctx context.Context, a model.Attachment) (int64, error) {
	res, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO attachments
		 (owner_type, owner_key, filename, stored_name, mime, size, sha256, visibility, uploaded_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.OwnerType, a.OwnerKey, a.Filename, a.StoredName, a.Mime, a.Size, a.SHA256,
		a.Visibility, a.UploadedBy, a.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("insert attachment: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("attachment id: %w", err)
	}
	return id, nil
}

const attachmentColumns = `id, owner_type, owner_key, filename, stored_name, mime, size, sha256, visibility, uploaded_by, created_at`

func scanAttachment(sc scanner) (model.Attachment, error) {
	var a model.Attachment
	err := sc.Scan(
		&a.ID, &a.OwnerType, &a.OwnerKey, &a.Filename, &a.StoredName, &a.Mime, &a.Size,
		&a.SHA256, &a.Visibility, &a.UploadedBy, &a.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Attachment{}, ErrNotFound
		}
		return model.Attachment{}, fmt.Errorf("scan attachment: %w", err)
	}
	return a, nil
}
