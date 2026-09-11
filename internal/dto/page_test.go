package dto

import (
	"net/url"
	"strings"
	"testing"

	"example.com/server/internal/model"
)

func TestUsersPageDataPrevNext(t *testing.T) {
	tests := []struct {
		name        string
		page        int
		pages       int
		wantPrev    int
		wantNext    int
		wantHasPrev bool
		wantHasNext bool
	}{
		{"首页", 1, 3, 1, 2, false, true},
		{"中间页", 2, 3, 1, 3, true, true},
		{"末页", 3, 3, 2, 3, true, false},
		{"空结果集", 1, 0, 1, 1, false, false},
		{"越界页码", 9, 3, 8, 9, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := UsersPageData{Page: tt.page, Pages: tt.pages}
			data.HasPrev = data.Page > 1 && data.Pages > 0
			data.HasNext = data.Page < data.Pages

			if got := data.PrevPage(); got != tt.wantPrev {
				t.Errorf("PrevPage() = %d, want %d", got, tt.wantPrev)
			}
			if got := data.NextPage(); got != tt.wantNext {
				t.Errorf("NextPage() = %d, want %d", got, tt.wantNext)
			}
			if data.HasPrev != tt.wantHasPrev {
				t.Errorf("HasPrev = %v, want %v", data.HasPrev, tt.wantHasPrev)
			}
			if data.HasNext != tt.wantHasNext {
				t.Errorf("HasNext = %v, want %v", data.HasNext, tt.wantHasNext)
			}
		})
	}
}

func TestUsersPageDataQueryStringEmpty(t *testing.T) {
	data := UsersPageData{}
	if got := data.QueryString(1); got != "" {
		t.Errorf("无条件时 QueryString(1) = %q, want 空串", got)
	}
	if got := data.QueryString(0); got != "" {
		t.Errorf("非法页码 QueryString(0) = %q, want 空串", got)
	}
}

func TestUsersPageDataQueryStringKeepsFilters(t *testing.T) {
	data := UsersPageData{
		Keyword: "张三",
		Status:  "active",
		SortBy:  model.SortFieldName,
		Order:   "asc",
		Size:    20,
		Page:    1,
		Pages:   5,
	}

	got := data.QueryString(3)
	if !strings.HasPrefix(got, "?") {
		t.Fatalf("QueryString() = %q, want 以 ? 开头", got)
	}
	values, err := url.ParseQuery(strings.TrimPrefix(got, "?"))
	if err != nil {
		t.Fatalf("生成的查询串无法被解析: %v (%q)", err, got)
	}
	if values.Get("page") != "3" {
		t.Errorf("page = %q, want 3", values.Get("page"))
	}
	if values.Get("keyword") != "张三" {
		t.Errorf("keyword = %q, want 中文原值", values.Get("keyword"))
	}
	if values.Get("status") != "active" || values.Get("order") != "asc" {
		t.Errorf("过滤条件丢失: %v", values)
	}
	if values.Get("sort_by") != "name" {
		t.Errorf("sort_by = %q, want name", values.Get("sort_by"))
	}
	if values.Get("page_size") != "20" {
		t.Errorf("page_size = %q, want 20", values.Get("page_size"))
	}
	// 中文与特殊字符必须被正确转义。
	if strings.Contains(got, "张三") {
		t.Errorf("查询串未做百分号编码: %q", got)
	}
}

func TestUsersPageDataQueryStringOmitsDefaults(t *testing.T) {
	data := UsersPageData{SortBy: model.DefaultSortField, Page: 1, Pages: 3}
	got := data.QueryString(1)
	if got != "" {
		t.Errorf("仅默认排序时 QueryString(1) = %q, want 空串", got)
	}
	if got := data.QueryString(2); !strings.Contains(got, "page=2") {
		t.Errorf("QueryString(2) = %q, want 含 page=2", got)
	}
}

func TestPageDataIsEmbeddedInEveryPageModel(t *testing.T) {
	home := HomePageData{PageData: PageData{Title: "首页", AppName: "App"}}
	users := UsersPageData{PageData: PageData{Title: "用户", AppName: "App"}}
	errPage := ErrorPageData{PageData: PageData{Title: "出错", AppName: "App"}, Status: 404}

	for _, pd := range []PageData{home.PageData, users.PageData, errPage.PageData} {
		if pd.Title == "" || pd.AppName == "" {
			t.Errorf("页面模型未正确内嵌 PageData: %+v", pd)
		}
	}
	if errPage.Status != 404 {
		t.Errorf("ErrorPageData.Status = %d, want 404", errPage.Status)
	}
}

func TestEndpointAndLayerDocsArePlainData(t *testing.T) {
	doc := EndpointDoc{Method: "GET", Path: "/api/v1/users", Summary: "列表", Example: "curl"}
	if doc.Method != "GET" || doc.Path != "/api/v1/users" {
		t.Errorf("EndpointDoc = %+v", doc)
	}
	layer := LayerDoc{Name: "Model", Package: "internal/model", Duty: "领域模型"}
	if layer.Name != "Model" || layer.Package != "internal/model" {
		t.Errorf("LayerDoc = %+v", layer)
	}
}
