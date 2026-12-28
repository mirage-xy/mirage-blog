// Package perm 判定「谁能对什么资源做什么」。
// 它是纯函数：不查库，不碰 HTTP。调用方把已经取到的身份和资源传进来。
package perm

import "mirage/internal/model"

// Action 是一个动作。
type Action string

const (
	ActionRead   Action = "read"
	ActionWrite  Action = "write"
	ActionDelete Action = "delete"
	ActionAdmin  Action = "admin"
)

// Resource 是被判定的对象。
type Resource struct {
	Type       string // post | section | section_page | attachment
	Visibility string // public | private
	Status     string // draft | published；板块没有草稿，调用方填 published
	OwnerID    int64
}

// Can 按固定顺序判定。顺序本身是规则的一部分，不要在 handler 里再写一套。
//
//  1. 没有用户：只能读，而且资源必须公开；文章还得是已发布。
//  2. 停用账号：全部拒绝。Cookie 还在也不算数。
//  3. 站长：一律允许。
//  4. 其他角色：本期没有，一律拒绝。
func Can(user *model.User, a Action, r Resource) bool {
	if user == nil {
		if a != ActionRead || r.Visibility != "public" {
			return false
		}
		if r.Type == "post" && r.Status != "published" {
			return false
		}
		return true
	}
	if user.Status == "disabled" {
		return false
	}
	if user.Role == "owner" {
		return true
	}
	return false
}

// IsOwner 表示这个用户是在用的站长。角色判断只放在这里。
func IsOwner(user *model.User) bool {
	return user != nil && user.Status != "disabled" && user.Role == "owner"
}

// PostResource 把文章收成 Resource。
func PostResource(p model.Post) Resource {
	var owner int64
	if p.AuthorID != nil {
		owner = *p.AuthorID
	}
	return Resource{Type: "post", Visibility: p.Visibility, Status: p.Status, OwnerID: owner}
}

// SectionResource 把板块收成 Resource。板块没有草稿。
func SectionResource(sec model.Section) Resource {
	return Resource{Type: "section", Visibility: sec.Visibility, Status: "published"}
}

// PageResource 把子页面收成 Resource。
func PageResource(p model.SectionPage) Resource {
	return Resource{Type: "section_page", Visibility: p.Visibility, Status: "published"}
}

// ReadFilter 是列表查询用的状态和可见性。
// 站长不过滤；其他人只看已发布且公开的。空字符串表示这一维不过滤。
func ReadFilter(user *model.User) (status, visibility string) {
	if IsOwner(user) {
		return "", ""
	}
	return "published", "public"
}
