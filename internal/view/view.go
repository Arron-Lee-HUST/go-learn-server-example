// Package view 是 MVC 中的 V（View）层：把领域对象与 DTO 渲染为具体的传输表示。
//
// 对 JSON API 而言，View 就是统一响应包体与序列化过程；对浏览器访问的页面而言，
// View 是 html/template 渲染出的 HTML。两者共用同一个 View 实例，Controller 因此
// 完全不需要关心 Content-Type、状态码与序列化细节。
//
// 模板通过 go:embed 在编译期打进二进制，部署时不需要携带任何额外文件。
package view

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"example.com/server/internal/dto"
	"example.com/server/internal/model"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/valid"
)

// 对外暴露的模板文件名。
const (
	TemplateHome  = "home.html"
	TemplateUsers = "users.html"
	TemplateError = "error.html"
)

// 模板内部标识。
const (
	layoutName  = "layout"
	layoutFile  = "templates/layout.html"
	templateDir = "templates"

	contentTypeHTML = "text/html; charset=utf-8"
)

// templateFS 在编译期内嵌全部 HTML 模板。
//
//go:embed templates/*.html
var templateFS embed.FS

// View 渲染 JSON 与 HTML 两类响应。
//
// 构造完成后 View 即为只读（模板已解析、日志器与时间源均并发安全），
// 可被任意数量的请求并发复用。
type View struct {
	pages map[string]*template.Template
	log   *slog.Logger
	now   func() time.Time
}

// Option 是构造 View 的可选配置。
type Option func(*View)

// WithClock 注入时间源，使响应中的 timestamp 在测试中可复现。
func WithClock(now func() time.Time) Option {
	return func(v *View) {
		if now != nil {
			v.now = now
		}
	}
}

// New 解析编译期内嵌的模板并构造 View。
func New(log *slog.Logger, opts ...Option) (*View, error) {
	return NewFromFS(templateFS, log, opts...)
}

// NewFromFS 从任意 fs.FS 解析模板，便于测试注入自定义模板集。
func NewFromFS(fsys fs.FS, log *slog.Logger, opts ...Option) (*View, error) {
	if fsys == nil {
		return nil, fmt.Errorf("view: template filesystem is required")
	}
	v := &View{
		pages: make(map[string]*template.Template, 4),
		log:   log,
		now:   func() time.Time { return time.Now().UTC() },
	}
	if v.log == nil {
		v.log = slog.Default()
	}
	for _, opt := range opts {
		if opt != nil {
			opt(v)
		}
	}

	for _, page := range []string{TemplateHome, TemplateUsers, TemplateError} {
		// layout 与页面成对解析：每个页面独立定义 "content"，避免同名模板相互覆盖。
		tpl, err := template.New("").
			Funcs(funcMap()).
			Option("missingkey=zero"). // 缺失的 map 键渲染为零值，而不是 <no value>
			ParseFS(fsys, layoutFile, templateDir+"/"+page)
		if err != nil {
			return nil, fmt.Errorf("view: parse template %s: %w", page, err)
		}
		if tpl.Lookup(layoutName) == nil {
			return nil, fmt.Errorf("view: template %s does not define %q", page, layoutName)
		}
		v.pages[page] = tpl
	}
	return v, nil
}

// Success 写出 200 与统一响应包体。
func (v *View) Success(w http.ResponseWriter, r *http.Request, data any) {
	v.write(w, r, http.StatusOK, httpx.CodeOK, "ok", data, nil)
}

// Created 写出 201 与统一响应包体。
func (v *View) Created(w http.ResponseWriter, r *http.Request, data any) {
	v.write(w, r, http.StatusCreated, httpx.CodeOK, "created", data, nil)
}

// NoContent 写出 204，不携带响应体。
func (v *View) NoContent(w http.ResponseWriter) {
	httpx.WriteNoContent(w)
}

// Failure 写出错误响应。
//
// 签名与 middleware.ErrorHandler 完全一致，因此可直接注入 Recovery 等中间件，
// 中间件层无需反向依赖 view 包。
func (v *View) Failure(w http.ResponseWriter, r *http.Request, err *httpx.Error) {
	he := err
	if he == nil {
		he = httpx.Internal()
	}
	status := he.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	code := he.Code
	if code == 0 {
		code = httpx.CodeInternal
	}
	message := he.Message
	if message == "" {
		message = strings.ToLower(http.StatusText(status))
	}
	if message == "" {
		message = "error"
	}
	v.write(w, r, status, code, message, nil, valid.FieldsOrNil(he))
}

// JSON 直接写出任意 JSON 值，不包裹统一包体，供探针等轻量场景使用。
func (v *View) JSON(w http.ResponseWriter, status int, body any) {
	if err := httpx.WriteJSON(w, status, body); err != nil {
		v.log.Error("write json response failed", "status", status, "error", err)
	}
}

// HTML 渲染指定模板并写出。
//
// 先把结果渲染进缓冲区再写入 ResponseWriter：模板执行失败时不会产生
// 「已发送 200 + 半截 HTML」的破损响应。
func (v *View) HTML(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	tpl, ok := v.pages[name]
	if !ok {
		v.log.Error("unknown template requested", "template", name)
		v.plainError(w, http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, layoutName, data); err != nil {
		v.log.ErrorContext(requestContext(r), "render template failed",
			"template", name, "error", err)
		v.plainError(w, http.StatusInternalServerError)
		return
	}

	h := w.Header()
	h.Set("Content-Type", contentTypeHTML)
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		v.log.ErrorContext(requestContext(r), "write html response failed",
			"template", name, "error", err)
	}
}

// ErrorPage 渲染 HTML 错误页，供面向浏览器的路由使用。
func (v *View) ErrorPage(w http.ResponseWriter, r *http.Request, data dto.ErrorPageData) {
	if data.Status == 0 {
		data.Status = http.StatusInternalServerError
	}
	v.HTML(w, r, data.Status, TemplateError, data)
}

// write 组装并写出统一响应包体。
func (v *View) write(w http.ResponseWriter, r *http.Request, status, code int, message string, data any, fields valid.Errors) {
	body := dto.Envelope{
		Code:      code,
		Message:   message,
		Data:      data,
		RequestID: httpx.RequestIDFromContext(requestContext(r)),
		Timestamp: v.now().UnixMilli(),
	}
	if len(fields) > 0 {
		body.Errors = fields
		body.Data = nil
	}
	v.JSON(w, status, body)
}

// plainError 在模板本身不可用时的兜底响应，避免递归渲染错误页。
func (v *View) plainError(w http.ResponseWriter, status int) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(http.StatusText(status)))
}

// requestContext 安全地取出请求上下文。
func requestContext(r *http.Request) context.Context {
	if r == nil {
		return context.Background()
	}
	return r.Context()
}

// funcMap 注册模板函数。命名与 Go 标准库风格保持一致：小写、动词或名词。
func funcMap() template.FuncMap {
	return template.FuncMap{
		"json":        prettyJSON,
		"timefmt":     formatTime,
		"statusLabel": statusLabel,
		"statusClass": statusClass,
		"methodClass": methodClass,
		"upper":       strings.ToUpper,
		"add":         func(a, b int) int { return a + b },
		"seq": func(n int) []int {
			out := make([]int, 0, max(n, 0))
			for i := 1; i <= n; i++ {
				out = append(out, i)
			}
			return out
		},
	}
}

// prettyJSON 把任意值渲染为缩进 JSON 字符串，用于页面内展示示例报文。
func prettyJSON(value any) string {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}

// formatTime 以本地可读格式输出时间，零值显示为占位符。
func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

// statusLabel 返回用户状态的中文标签。
func statusLabel(status string) string {
	switch model.UserStatus(strings.ToLower(strings.TrimSpace(status))) {
	case model.UserStatusActive:
		return "启用"
	case model.UserStatusInactive:
		return "停用"
	case model.UserStatusDisabled:
		return "禁用"
	default:
		return status
	}
}

// statusClass 返回状态徽标的样式类名。
func statusClass(status string) string {
	switch model.UserStatus(strings.ToLower(strings.TrimSpace(status))) {
	case model.UserStatusActive:
		return "badge badge-ok"
	case model.UserStatusInactive:
		return "badge badge-warn"
	case model.UserStatusDisabled:
		return "badge badge-bad"
	default:
		return "badge"
	}
}

// methodClass 返回 HTTP 方法徽标的样式类名。
func methodClass(method string) string {
	switch strings.ToUpper(method) {
	case http.MethodGet:
		return "method method-get"
	case http.MethodPost:
		return "method method-post"
	case http.MethodPut:
		return "method method-put"
	case http.MethodPatch:
		return "method method-patch"
	case http.MethodDelete:
		return "method method-delete"
	default:
		return "method"
	}
}
