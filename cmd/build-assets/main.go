// build-assets 把 static/src 里的资源按内容哈希后写入 static/public，并生成 manifest.json。
// 模板里的 asset 只认逻辑路径，到了生产环境再由 manifest 换成带哈希的文件名。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var cssURL = regexp.MustCompile(`url\(\s*(?:"([^"]+)"|'([^']+)'|([^)\s]+))\s*\)`)

type asset struct {
	src  string // 相对 static/src 的逻辑路径，使用斜杠
	dest string // 相对 static/public 的输出路径，使用斜杠
	data []byte
}

func main() {
	src := flag.String("src", "static/src", "静态资源源目录")
	out := flag.String("out", "static/public", "构建产物目录")
	flag.Parse()

	if err := build(*src, *out); err != nil {
		fmt.Fprintf(os.Stderr, "build assets: %v\n", err)
		os.Exit(1)
	}
}

func build(srcDir, outDir string) error {
	assets, err := collect(srcDir)
	if err != nil {
		return err
	}

	// 先确定所有非 CSS 文件的哈希名，CSS 里的 URL 才能改写到对应产物。
	bySrc := make(map[string]*asset, len(assets))
	manifest := make(map[string]string, len(assets))
	for _, a := range assets {
		bySrc[a.src] = a
		if strings.EqualFold(path.Ext(a.src), ".css") {
			continue
		}
		if a.src == "fonts/OFL.txt" {
			a.dest = a.src
		} else {
			a.dest = hashedName(a.src, a.data)
		}
		manifest[a.src] = a.dest
	}

	for _, a := range assets {
		if !strings.EqualFold(path.Ext(a.src), ".css") {
			continue
		}
		rewritten, err := rewriteCSS(a, bySrc)
		if err != nil {
			return err
		}
		a.data = rewritten
		a.dest = hashedName(a.src, a.data)
		manifest[a.src] = a.dest
	}

	if err := os.RemoveAll(outDir); err != nil {
		return fmt.Errorf("clean output: %w", err)
	}
	for _, a := range assets {
		target := filepath.Join(outDir, filepath.FromSlash(a.dest))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, a.data, 0o644); err != nil {
			return err
		}
	}

	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	manifestJSON = append(manifestJSON, '\n')
	if err := os.WriteFile(filepath.Join(outDir, "manifest.json"), manifestJSON, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %d assets and manifest.json to %s\n", len(assets), outDir)
	return nil
}

func collect(srcDir string) ([]*asset, error) {
	var assets []*asset
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		assets = append(assets, &asset{src: filepath.ToSlash(rel), data: data})
		return nil
	})
	return assets, err
}

func hashedName(rel string, data []byte) string {
	sum := sha256.Sum256(data)
	ext := path.Ext(rel)
	stem := strings.TrimSuffix(path.Base(rel), ext)
	name := stem + "." + hex.EncodeToString(sum[:4]) + ext
	if dir := path.Dir(rel); dir != "." {
		return dir + "/" + name
	}
	return name
}

// rewriteCSS 把 CSS 里的相对 url() 指向哈希后的文件。
func rewriteCSS(a *asset, bySrc map[string]*asset) ([]byte, error) {
	content := string(a.data)
	var firstErr error
	out := cssURL.ReplaceAllStringFunc(content, func(match string) string {
		if firstErr != nil {
			return match
		}
		parts := cssURL.FindStringSubmatch(match)
		ref := parts[1]
		if ref == "" {
			ref = parts[2]
		}
		if ref == "" {
			ref = parts[3]
		}
		if isExternalURL(ref) {
			return match
		}

		pathPart, suffix := splitURLSuffix(ref)
		srcRef := path.Clean(path.Join(path.Dir(a.src), pathPart))
		target, ok := bySrc[srcRef]
		if !ok || target.dest == "" {
			firstErr = fmt.Errorf("%s references unknown or not-yet-hashed asset %q", a.src, ref)
			return match
		}
		next, err := filepath.Rel(filepath.FromSlash(path.Dir(a.src)), filepath.FromSlash(target.dest))
		if err != nil {
			firstErr = err
			return match
		}
		return `url("` + filepath.ToSlash(next) + suffix + `")`
	})
	if firstErr != nil {
		return nil, firstErr
	}
	return []byte(out), nil
}

func isExternalURL(ref string) bool {
	return strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "http:") ||
		strings.HasPrefix(ref, "https:") || strings.HasPrefix(ref, "//") ||
		strings.HasPrefix(ref, "#")
}

func splitURLSuffix(ref string) (string, string) {
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		return ref[:i], ref[i:]
	}
	return ref, ""
}
