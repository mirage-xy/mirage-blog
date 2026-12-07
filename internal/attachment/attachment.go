// Package attachment 预定附件的上传和下载边界。
// 本期只留签名，不实现落盘和 HTTP。表和 store 方法已经在，真要存文件时再补。
package attachment

import (
	"context"
	"errors"
	"io"
)

// ErrNotImplemented 表示这条路径本期没有实现。
var ErrNotImplemented = errors.New("attachment: not implemented")

// Meta 是要写进数据库的附件元数据。
type Meta struct {
	OwnerType  string
	OwnerKey   string
	Filename   string
	StoredName string
	Mime       string
	Size       int64
	SHA256     string
	Visibility string
}

// Uploader 把上传流落到磁盘并返回元数据。
// 实现时必须用哈希做磁盘文件名，不能用原始文件名拼路径。
type Uploader interface {
	Save(ctx context.Context, ownerType, ownerKey, filename string, r io.Reader) (Meta, error)
}

// Server 按权限把附件写回响应。签名放在这里，是为了下载鉴权不散落到 web 层。
type Server interface {
	Open(ctx context.Context, id int64) (io.ReadCloser, Meta, error)
}
