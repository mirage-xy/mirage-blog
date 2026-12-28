// Package assets 把模板里的逻辑路径解析成浏览器要请求的 URL。
// 开发模式直接拼路径；生产模式查构建期的 manifest，文件名带内容哈希。
package assets

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
)

// Resolver 解析资源名。
type Resolver struct {
	dev      bool
	manifest map[string]string
}

// New 打开解析器。manifestPath 不存在时退回原路径，这样没跑构建也能本地看页面。
func New(dev bool, manifestPath string) (*Resolver, error) {
	r := &Resolver{dev: dev, manifest: map[string]string{}}
	if dev || manifestPath == "" {
		return r, nil
	}
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return r, nil
		}
		return nil, fmt.Errorf("read asset manifest: %w", err)
	}
	if err := json.Unmarshal(b, &r.manifest); err != nil {
		return nil, fmt.Errorf("parse asset manifest: %w", err)
	}
	return r, nil
}

// URL 返回 /assets/ 下的路径。
func (r *Resolver) URL(name string) string {
	name = strings.TrimPrefix(name, "/")
	if r != nil && !r.dev {
		if hashed, ok := r.manifest[name]; ok {
			name = hashed
		}
	}
	return path.Clean("/assets/" + name)
}
