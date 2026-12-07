// Package model 是领域模型：只有结构体，不 import 任何项目内的包。
package model

// Section 是一个板块。
type Section struct {
	Slug       string
	Title      string
	Icon       string
	Summary    string
	Color      string
	IntroMD    string
	Cover      *string
	Visibility string // public | private
	InNav      bool   // 是否出现在顶栏导航
	CountLabel string // 卡片右下角的计数文案，手填，留空不显示
	SortOrder  int
	CreatedAt  int64
	UpdatedAt  int64
}

// User 是一个账号。本期只有站长一条。
type User struct {
	ID           int64
	Username     string
	DisplayName  string
	Email        *string
	PasswordHash string
	Role         string // owner
	Status       string // active | disabled
	CreatedAt    int64
	UpdatedAt    int64
	LastLoginAt  *int64
}

// SectionPage 是板块下的一个子页面。
type SectionPage struct {
	ID         int64
	Section    string
	Slug       string
	Title      string
	Icon       string
	Summary    string
	BodyMD     string
	Visibility string
	SortOrder  int
	CreatedAt  int64
	UpdatedAt  int64
}

// ShareLink 是一条分享链接。密码只存哈希。
type ShareLink struct {
	ID           int64
	Token        string
	TargetType   string
	TargetKey    string
	PasswordHash *string
	ExpiresAt    *int64
	MaxVisits    *int64
	VisitCount   int64
	CreatedBy    *int64
	CreatedAt    int64
	Revoked      bool
}

// Attachment 是附件元数据。文件本体不在数据库里。本期不实现上传。
type Attachment struct {
	ID         int64
	OwnerType  string
	OwnerKey   string
	Filename   string
	StoredName string
	Mime       string
	Size       int64
	SHA256     string
	Visibility string
	UploadedBy *int64
	CreatedAt  int64
}

// Post 是一篇文章。时间一律 Unix 秒，可空的字段用指针。
type Post struct {
	ID               int64
	Slug             string
	Title            string
	Summary          string
	BodyMD           string
	Section          string
	AuthorID         *int64
	Tags             string // 原始 JSON 数组文本，如 ["Go","Nginx"]
	Cover            *string
	Status           string // draft | published
	Visibility       string // public | private
	ReadingMinutes   int
	PublishedAt      *int64 // 草稿为空
	ContentUpdatedAt *int64
	CreatedAt        int64
	UpdatedAt        int64
	SortOrder        int
}
