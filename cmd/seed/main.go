// seed 把空库变成能登录的站：建表、默认板块、默认设置、站长账号。
// 重复执行是安全的：已有的板块、设置和账号都不会被盖掉。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"mirage/internal/auth"
	"mirage/internal/model"
	"mirage/internal/store"
)

func main() {
	dbPath := flag.String("db", env("MIRAGE_DB", "data.db"), "数据库路径")
	flag.Parse()

	password := os.Getenv("MIRAGE_OWNER_PASSWORD")
	ctx := context.Background()
	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "打开数据库失败: %v\n", err)
		os.Exit(1)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "迁移失败: %v\n", err)
		os.Exit(1)
	}

	now := time.Now().Unix()
	sections := []model.Section{
		{Slug: "notes", Title: "手记", Icon: "📓", Color: "#C26D7C", Visibility: "public", InNav: true, SortOrder: 1, CreatedAt: now, UpdatedAt: now, Summary: "技术笔记、踩坑与折腾记录"},
		{Slug: "about", Title: "关于", Icon: "🌸", Color: "#6E7FA3", Visibility: "public", InNav: false, SortOrder: 2, CreatedAt: now, UpdatedAt: now, Summary: "这是谁的小站"},
		{Slug: "guestbook", Title: "留言", Icon: "💌", Color: "#A9707A", Visibility: "public", InNav: true, SortOrder: 3, CreatedAt: now, UpdatedAt: now, Summary: "想来坐坐的话"},
	}
	for _, sec := range sections {
		if _, err := st.SectionBySlug(ctx, sec.Slug); err == nil {
			continue
		}
		if err := st.UpsertSection(ctx, sec); err != nil {
			fmt.Fprintf(os.Stderr, "写入板块 %s 失败: %v\n", sec.Slug, err)
			os.Exit(1)
		}
	}

	defaults := map[string]string{
		"site_title":       "mirage wzy",
		"site_url":         "http://www.miragewzy.online",
		"site_subtitle":    "写点代码，记点坑",
		"site_description": "一个工程师的私人小站：技术笔记、踩坑记录和碎碎念。",
		"site_author":      "Mirage",
		"site_since":       "2026",
		"home_tags":        `["Go","Nginx","SQLite","踩坑"]`,
		"home_status":      "在写代码",
		"theme_today":      "auto",
	}
	for k, v := range defaults {
		if err := st.SetSettingIfMissing(ctx, k, v); err != nil {
			fmt.Fprintf(os.Stderr, "写入设置 %s 失败: %v\n", k, err)
			os.Exit(1)
		}
	}

	if _, err := st.UserByUsername(ctx, "owner"); err != nil {
		if password == "" {
			fmt.Fprintln(os.Stderr, "还没有站长账号，请设置 MIRAGE_OWNER_PASSWORD 后再跑一次。")
			os.Exit(1)
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			fmt.Fprintf(os.Stderr, "密码哈希失败: %v\n", err)
			os.Exit(1)
		}
		if _, err := st.CreateUser(ctx, model.User{
			Username: "owner", DisplayName: "Mirage", PasswordHash: hash,
			Role: "owner", Status: "active", CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "创建站长失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("已创建站长 owner。这个密码之后只活在数据库里，环境变量可以丢掉。")
	} else {
		fmt.Println("站长已存在，没有改密码。")
	}
	fmt.Println("seed 完成：手记、关于、留言三个板块，设置已就位。")
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
