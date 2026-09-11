package dto

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/model"
	"example.com/server/pkg/valid"
)

// dtoTime 提供确定性时间基准。
func dtoTime() time.Time {
	return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
}

// fieldNames 提取字段错误的字段名，便于断言。
func fieldNames(err error) []string {
	fields := valid.FieldsOrNil(err)
	names := make([]string, 0, len(fields))
	for _, fe := range fields {
		names = append(names, fe.Field)
	}
	return names
}

func TestCreateUserRequestNormalize(t *testing.T) {
	req := CreateUserRequest{Name: "  张三  ", Email: "  ZhangSan@Example.COM ", Status: "  ACTIVE "}
	req.Normalize()
	if req.Name != "张三" {
		t.Errorf("Name = %q, want 张三", req.Name)
	}
	if req.Email != "ZhangSan@Example.COM" {
		t.Errorf("Normalize 只应去空白，不应改变大小写: %q", req.Email)
	}
	if req.Status != "active" {
		t.Errorf("Status = %q, want active", req.Status)
	}
}

func TestCreateUserRequestValidate(t *testing.T) {
	tests := []struct {
		name       string
		req        CreateUserRequest
		wantFields []string
	}{
		{"合法请求", CreateUserRequest{Name: "张三", Email: "zhangsan@example.com", Status: "active"}, nil},
		{"状态为空表示使用默认值", CreateUserRequest{Name: "张三", Email: "zhangsan@example.com"}, nil},
		// status 为空表示「使用默认值」，valid.OneOf 对空值放行，因此不产生 status 错误。
		{"必填字段缺失", CreateUserRequest{}, []string{"name", "email"}},
		{"邮箱格式错误", CreateUserRequest{Name: "张三", Email: "nope", Status: "active"}, []string{"email"}},
		{"状态非法", CreateUserRequest{Name: "张三", Email: "a@example.com", Status: "ghost"}, []string{"status"}},
		{"名称超长", CreateUserRequest{Name: strings.Repeat("名", model.UserNameMaxRunes+1), Email: "a@example.com"}, []string{"name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
			if len(tt.wantFields) == 0 {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() = nil, want 字段错误 %v", tt.wantFields)
			}
			got := strings.Join(fieldNames(err), ",")
			want := strings.Join(tt.wantFields, ",")
			if !strings.Contains(got, want) {
				t.Errorf("错误字段 = %q, want 含 %q", got, want)
			}
		})
	}
}

func TestCreateUserRequestRejectsControlChars(t *testing.T) {
	req := CreateUserRequest{Name: "bad" + string(rune(7)) + "name", Email: "a@example.com"}
	err := req.Validate()
	if err == nil {
		t.Fatal("含控制字符的名称应校验失败")
	}
	if !strings.Contains(strings.Join(fieldNames(err), ","), "name") {
		t.Errorf("错误字段 = %v, want 含 name", fieldNames(err))
	}
}

func TestUpdateUserRequestPartialSemantics(t *testing.T) {
	name := "  张三丰  "
	req := UpdateUserRequest{Name: &name}
	req.Normalize()
	if req.Name == nil || *req.Name != "张三丰" {
		t.Errorf("Name = %v, want 已去空白的 张三丰", req.Name)
	}
	if req.Email != nil || req.Status != nil {
		t.Error("未提供的字段必须保持 nil，以区分「未提供」与「显式置空」")
	}
	if err := req.Validate(); err != nil {
		t.Errorf("Validate() error = %v", err)
	}
	if got := req.Fields(); len(got) != 1 || got[0] != "name" {
		t.Errorf("Fields() = %v, want [name]", got)
	}
}

func TestUpdateUserRequestRequiresAtLeastOneField(t *testing.T) {
	req := UpdateUserRequest{}
	err := req.Validate()
	if err == nil {
		t.Fatal("空更新请求应校验失败")
	}
	fields := fieldNames(err)
	if len(fields) != 1 || fields[0] != "body" {
		t.Errorf("错误字段 = %v, want [body]", fields)
	}
	if len(req.Fields()) != 0 {
		t.Errorf("Fields() = %v, want 空", req.Fields())
	}
}

func TestUpdateUserRequestValidatesProvidedFields(t *testing.T) {
	badEmail := "not-an-email"
	badStatus := "ghost"
	emptyName := "   "

	tests := []struct {
		name string
		req  UpdateUserRequest
		want string
	}{
		{"邮箱格式错误", UpdateUserRequest{Email: &badEmail}, "email"},
		{"状态非法", UpdateUserRequest{Status: &badStatus}, "status"},
		{"名称置空", UpdateUserRequest{Name: &emptyName}, "name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.Normalize()
			err := tt.req.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want %s 字段错误", tt.want)
			}
			if !strings.Contains(strings.Join(fieldNames(err), ","), tt.want) {
				t.Errorf("错误字段 = %v, want 含 %s", fieldNames(err), tt.want)
			}
		})
	}
}

func TestUpdateUserRequestStatusIsNormalized(t *testing.T) {
	status := "  INACTIVE "
	req := UpdateUserRequest{Status: &status}
	req.Normalize()
	if *req.Status != "inactive" {
		t.Errorf("Status = %q, want inactive", *req.Status)
	}
	if err := req.Validate(); err != nil {
		t.Errorf("归一化后应校验通过: %v", err)
	}
	if got := req.Fields(); len(got) != 1 || got[0] != "status" {
		t.Errorf("Fields() = %v, want [status]", got)
	}
}

func TestChangeStatusRequest(t *testing.T) {
	req := ChangeStatusRequest{Status: "  DISABLED "}
	req.Normalize()
	if req.Status != "disabled" {
		t.Errorf("Status = %q, want disabled", req.Status)
	}
	if err := req.Validate(); err != nil {
		t.Errorf("Validate() error = %v", err)
	}

	req = ChangeStatusRequest{Status: "ghost"}
	err := req.Validate()
	if err == nil {
		t.Fatal("非法状态应校验失败")
	}
	if !strings.Contains(strings.Join(fieldNames(err), ","), "status") {
		t.Errorf("错误字段 = %v, want 含 status", fieldNames(err))
	}

	req = ChangeStatusRequest{}
	if err := req.Validate(); err == nil {
		t.Error("空状态应校验失败")
	}
}

func TestListUsersQueryNormalizeAndValidate(t *testing.T) {
	query := ListUsersQuery{Keyword: "  Alice  ", Status: " ACTIVE ", SortBy: " NAME ", Order: " ASC "}
	query.Normalize()
	if query.Keyword != "Alice" || query.Status != "active" || query.SortBy != "name" || query.Order != "asc" {
		t.Errorf("归一化结果 = %+v", query)
	}
	if err := query.Validate(); err != nil {
		t.Errorf("Validate() error = %v", err)
	}
}

func TestListUsersQueryValidateRejectsBadValues(t *testing.T) {
	tests := []struct {
		name  string
		query ListUsersQuery
		want  string
	}{
		{"状态非法", ListUsersQuery{Status: "ghost"}, "status"},
		{"排序字段非法", ListUsersQuery{SortBy: "password"}, "sort_by"},
		{"排序方向非法", ListUsersQuery{Order: "sideways"}, "order"},
		{"页码为负", ListUsersQuery{Page: -1}, "page"},
		{"页大小为负", ListUsersQuery{Size: -5}, "page_size"},
		{"关键字超长", ListUsersQuery{Keyword: strings.Repeat("k", keywordMaxRunes+1)}, "keyword"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.query.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want %s 字段错误", tt.want)
			}
			if !strings.Contains(strings.Join(fieldNames(err), ","), tt.want) {
				t.Errorf("错误字段 = %v, want 含 %s", fieldNames(err), tt.want)
			}
		})
	}
}

func TestListUsersQueryAllowsZeroPaging(t *testing.T) {
	// 未传分页参数不应报错，由服务层收敛为默认值。
	query := ListUsersQuery{}
	if err := query.Validate(); err != nil {
		t.Errorf("Validate() error = %v", err)
	}
}

func TestNewUserResponse(t *testing.T) {
	user := model.NewUser("66666666-6666-4666-8666-000000000001", "张三", "zhangsan@example.com", model.UserStatusInactive, dtoTime())
	got := NewUserResponse(*user)
	if got.ID != user.ID || got.Name != user.Name || got.Email != user.Email {
		t.Errorf("出参 = %+v, want 与实体一致", got)
	}
	if got.Status != "inactive" {
		t.Errorf("Status = %q, want inactive", got.Status)
	}
	if !got.CreatedAt.Equal(dtoTime()) || !got.UpdatedAt.Equal(dtoTime()) {
		t.Errorf("时间 = (%v, %v)", got.CreatedAt, got.UpdatedAt)
	}

	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	for _, want := range []string{"id", "name", "email", "status", "created_at", "updated_at"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("JSON 缺少字段 %q: %s", want, data)
		}
	}
}

func TestNewUserListResponse(t *testing.T) {
	users := []model.User{
		*model.NewUser("77777777-7777-4777-8777-000000000001", "Alice", "alice@example.com", model.UserStatusActive, dtoTime()),
		*model.NewUser("77777777-7777-4777-8777-000000000002", "Bob", "bob@example.com", model.UserStatusActive, dtoTime()),
	}
	page := model.NewPage(users, 5, 2, 2)
	got := NewUserListResponse(page)

	if got.Total != 5 || got.Page != 2 || got.Size != 2 || got.Pages != 3 {
		t.Errorf("分页元信息 = %+v, want total=5 page=2 size=2 pages=3", got)
	}
	if len(got.Items) != 2 || got.Items[0].Name != "Alice" {
		t.Errorf("明细 = %+v", got.Items)
	}
}

func TestNewUserListResponseSerializesEmptyItemsAsArray(t *testing.T) {
	// 空列表必须序列化为 [] 而不是 null，否则前端需要额外判空。
	const quote = 34
	want := string(rune(quote)) + "items" + string(rune(quote)) + ":[]"

	got := NewUserListResponse(model.NewPage[model.User](nil, 0, 1, 20))
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if !strings.Contains(string(data), want) {
		t.Errorf("空列表应序列化为 %s, got %s", want, data)
	}
}
