package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"example.com/server/pkg/valid"
)

// QueryTag 是 DecodeQuery 识别的结构体标签名。
const QueryTag = "query"

// ErrInvalidDestination 表示 DecodeQuery 收到了不合法的目标参数。
var ErrInvalidDestination = errors.New("httpx: destination must be a non-nil pointer to struct")

// DecodeQuery 将 URL 查询参数绑定到 dst 指向的结构体。
//
// 字段通过 `query:"page"` 或 `query:"status,required"` 标签声明，未带标签的字段会被忽略。
// 支持的类型：string、bool、int 系列，以及上述类型的指针（用于区分「未传」与「传了零值」）。
// 所有取值都会先去除首尾空白；空白值等价于「未提供」，不会覆盖字段零值。
// 绑定或校验失败时返回的 error 中携带 valid.Errors，可用 valid.FieldsOrNil 取出字段明细。
func DecodeQuery(r *http.Request, dst any) error {
	if r == nil {
		return ErrInvalidDestination
	}
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return ErrInvalidDestination
	}
	sv := reflect.Indirect(rv)
	if sv.Kind() != reflect.Struct {
		return ErrInvalidDestination
	}

	values := r.URL.Query()
	st := sv.Type()
	v := valid.New(st.Name())

	for i := 0; i < st.NumField(); i++ {
		ft := st.Field(i)
		tag, ok := ft.Tag.Lookup(QueryTag)
		if !ok {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" || name == "-" {
			continue
		}
		field := sv.Field(i)
		if !field.CanSet() {
			continue
		}

		raw, present := firstQueryValue(values, name)
		if !present || strings.TrimSpace(raw) == "" {
			if opts == "required" {
				v.Required(name, "")
			}
			continue
		}
		if err := setQueryField(field, raw); err != nil {
			v.Add(name, "%s", err.Error())
		}
	}

	return v.Err()
}

// firstQueryValue 返回某个查询参数的第一个取值。
func firstQueryValue(values url.Values, name string) (string, bool) {
	raw, ok := values[name]
	if !ok || len(raw) == 0 {
		return "", false
	}
	return raw[0], true
}

// setQueryField 把字符串写入目标字段，必要时先为指针字段分配内存。
func setQueryField(field reflect.Value, raw string) error {
	t := field.Type()
	if t.Kind() == reflect.Pointer {
		elem := reflect.New(t.Elem())
		if err := setQueryField(elem.Elem(), raw); err != nil {
			return err
		}
		field.Set(elem)
		return nil
	}

	value := strings.TrimSpace(raw)
	switch t.Kind() {
	case reflect.String:
		// 与其它类型保持一致：统一使用去除首尾空白后的值。
		field.SetString(value)
	case reflect.Bool:
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("需要布尔值 true/false，收到 %q", raw)
		}
		field.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(value, 10, t.Bits())
		if err != nil || field.OverflowInt(n) {
			return fmt.Errorf("需要整数，收到 %q", raw)
		}
		field.SetInt(n)
	default:
		return fmt.Errorf("不支持的查询参数类型 %s", t.Kind())
	}
	return nil
}
