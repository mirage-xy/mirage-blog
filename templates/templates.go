// Package templates 把 HTML 模板嵌进二进制。
// embed 只能嵌当前目录下的文件，所以指令放在这里，不放进 cmd。
package templates

import "embed"

// FS 是全部页面模板。
//
//go:embed layouts pages partials admin
var FS embed.FS
