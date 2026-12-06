package perm

import "testing"

import "mirage/internal/model"

func TestVisitorCanOnlyReadPublicPublished(t *testing.T) {
	pub := Resource{Type: "post", Visibility: "public", Status: "published"}
	if !Can(nil, ActionRead, pub) {
		t.Fatal("访客该能读公开已发布文章")
	}
	draft := Resource{Type: "post", Visibility: "public", Status: "draft"}
	if Can(nil, ActionRead, draft) {
		t.Fatal("访客不该看见草稿")
	}
	priv := Resource{Type: "post", Visibility: "private", Status: "published"}
	if Can(nil, ActionRead, priv) {
		t.Fatal("访客不该看见私密文章")
	}
	if Can(nil, ActionWrite, pub) {
		t.Fatal("访客不该能写")
	}
	sec := Resource{Type: "section", Visibility: "public", Status: "published"}
	if !Can(nil, ActionRead, sec) {
		t.Fatal("访客该能读公开板块")
	}
}

func TestOwnerCanDoAnythingUntilDisabled(t *testing.T) {
	owner := &model.User{Role: "owner", Status: "active"}
	priv := Resource{Type: "post", Visibility: "private", Status: "draft"}
	if !Can(owner, ActionDelete, priv) {
		t.Fatal("站长该能删私密草稿")
	}
	owner.Status = "disabled"
	if Can(owner, ActionRead, Resource{Type: "post", Visibility: "public", Status: "published"}) {
		t.Fatal("停用账号不该再有任何权限")
	}
}

func TestUnknownRoleIsDenied(t *testing.T) {
	u := &model.User{Role: "reader", Status: "active"}
	if Can(u, ActionRead, Resource{Type: "post", Visibility: "public", Status: "published"}) {
		t.Fatal("本期没有普通用户，不该放行")
	}
}

func TestReadFilter(t *testing.T) {
	status, vis := ReadFilter(nil)
	if status != "published" || vis != "public" {
		t.Fatalf("访客过滤 = %s/%s", status, vis)
	}
	status, vis = ReadFilter(&model.User{Role: "owner", Status: "active"})
	if status != "" || vis != "" {
		t.Fatalf("站长不该被过滤，得到 %s/%s", status, vis)
	}
}
