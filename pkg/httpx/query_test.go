package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/server/pkg/valid"
)

type supportedQuery struct {
	Keyword string `query:"keyword"`
	Status  string `query:"status"`
	Page    int    `query:"page"`
	Size    int    `query:"page_size"`
	Flag    bool   `query:"flag"`
	Opt     *int   `query:"opt"`
	Ignored string // 没有 query 标签，应被忽略
	Skipped string `query:"-"`
}

type requiredQuery struct {
	ID string `query:"id,required"`
}

type floatQuery struct {
	Ratio float64 `query:"ratio"`
}

func mustRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	r, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatalf("http.NewRequest(%q) error = %v", target, err)
	}
	return r
}

func TestDecodeQueryBindsSupportedTypes(t *testing.T) {
	r := mustRequest(t, "/users?keyword=alice&status=active&page=3&page_size=25&flag=true&opt=7")
	var q supportedQuery
	if err := DecodeQuery(r, &q); err != nil {
		t.Fatalf("DecodeQuery() error = %v", err)
	}

	if q.Keyword != "alice" || q.Status != "active" {
		t.Errorf("字符串字段绑定错误: %+v", q)
	}
	if q.Page != 3 || q.Size != 25 {
		t.Errorf("整数字段绑定错误: page=%d size=%d", q.Page, q.Size)
	}
	if !q.Flag {
		t.Error("布尔字段应为 true")
	}
	if q.Opt == nil || *q.Opt != 7 {
		t.Errorf("指针字段应为 7，实际 %v", q.Opt)
	}
	if q.Ignored != "" || q.Skipped != "" {
		t.Errorf("无标签与 - 标签字段不应被绑定: %+v", q)
	}
}

func TestDecodeQueryLeavesZeroValuesWhenAbsent(t *testing.T) {
	r := mustRequest(t, "/users")
	q := supportedQuery{Page: 0, Size: 0}
	if err := DecodeQuery(r, &q); err != nil {
		t.Fatalf("DecodeQuery() error = %v", err)
	}
	if q.Page != 0 || q.Size != 0 || q.Flag || q.Opt != nil || q.Keyword != "" {
		t.Errorf("缺省参数应保持零值: %+v", q)
	}
}

func TestDecodeQueryTrimsAndTreatsBlankAsAbsent(t *testing.T) {
	r := mustRequest(t, "/users?keyword=%20%20alice%20%20&page=%204%20&opt=")
	var q supportedQuery
	if err := DecodeQuery(r, &q); err != nil {
		t.Fatalf("DecodeQuery() error = %v", err)
	}
	if q.Keyword != "alice" {
		t.Errorf("Keyword = %q, want alice", q.Keyword)
	}
	if q.Page != 4 {
		t.Errorf("Page = %d, want 4", q.Page)
	}
	if q.Opt != nil {
		t.Errorf("空值应视为未提供，Opt = %v", *q.Opt)
	}
}

func TestDecodeQueryReportsFieldErrors(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		wantField string
	}{
		{"非法整数", "/users?page=abc", "page"},
		{"整数越界", "/users?page=99999999999999999999", "page"},
		{"非法布尔", "/users?flag=maybe", "flag"},
		{"指针字段非法", "/users?opt=xyz", "opt"},
		{"缺少必填项", "/x", "id"},
		{"必填项为空", "/x?id=", "id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mustRequest(t, tt.target)
			var dst any = &supportedQuery{}
			if tt.wantField == "id" {
				dst = &requiredQuery{}
			}

			err := DecodeQuery(r, dst)
			if err == nil {
				t.Fatalf("DecodeQuery(%q) 期望返回错误", tt.target)
			}
			if !errors.Is(err, valid.ErrInvalidInput) {
				t.Errorf("错误应可被 errors.Is(err, valid.ErrInvalidInput) 判定，实际 %v", err)
			}
			fields := valid.FieldsOrNil(err)
			if len(fields) == 0 {
				t.Fatalf("应包含字段级明细，实际 %v", err)
			}
			if fields[0].Field != tt.wantField {
				t.Errorf("字段 = %q, want %q", fields[0].Field, tt.wantField)
			}
		})
	}
}

func TestDecodeQueryRejectsUnsupportedKind(t *testing.T) {
	r := mustRequest(t, "/x?ratio=1.5")
	var q floatQuery
	err := DecodeQuery(r, &q)
	if err == nil {
		t.Fatal("float64 暂不支持，应返回错误")
	}
	fields := valid.FieldsOrNil(err)
	if len(fields) != 1 || fields[0].Field != "ratio" {
		t.Errorf("应报告 ratio 字段错误，实际 %v", fields)
	}
}

func TestDecodeQueryRejectsInvalidDestination(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/users", nil)

	cases := []struct {
		name string
		dst  any
	}{
		{"非指针", supportedQuery{}},
		{"nil 指针", (*supportedQuery)(nil)},
		{"指向非结构体", new(int)},
		{"nil 目标", nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if err := DecodeQuery(r, tt.dst); !errors.Is(err, ErrInvalidDestination) {
				t.Errorf("DecodeQuery() error = %v, want ErrInvalidDestination", err)
			}
		})
	}

	if err := DecodeQuery(nil, &supportedQuery{}); !errors.Is(err, ErrInvalidDestination) {
		t.Errorf("nil 请求应返回 ErrInvalidDestination，实际 %v", err)
	}
}

func TestDecodeQueryUsesFirstRepeatedValue(t *testing.T) {
	r := mustRequest(t, "/users?keyword=first&keyword=second")
	var q supportedQuery
	if err := DecodeQuery(r, &q); err != nil {
		t.Fatalf("DecodeQuery() error = %v", err)
	}
	if q.Keyword != "first" {
		t.Errorf("Keyword = %q, want first", q.Keyword)
	}
}

func TestFirstQueryValue(t *testing.T) {
	r := mustRequest(t, "/users?empty=&present=1")
	values := r.URL.Query()

	if _, ok := firstQueryValue(values, "missing"); ok {
		t.Error("缺失参数应返回 ok=false")
	}
	if _, ok := firstQueryValue(values, "empty"); !ok {
		t.Error("存在但为空的参数应返回 ok=true（由调用方决定语义）")
	}
	if v, ok := firstQueryValue(values, "present"); !ok || v != "1" {
		t.Errorf("present = (%q, %v), want (1, true)", v, ok)
	}
}
