package buildinfo

import (
	"runtime"
	"strings"
	"testing"
)

// setBuildVars 临时覆盖构建期通过 -ldflags 注入的变量，并在用例结束后恢复原值，
// 因为包级变量是共享状态，不恢复会污染后续用例。
func setBuildVars(t *testing.T, version, commit, date string) {
	t.Helper()

	originalVersion, originalCommit, originalDate := Version, Commit, Date
	Version, Commit, Date = version, commit, date
	t.Cleanup(func() {
		Version, Commit, Date = originalVersion, originalCommit, originalDate
	})
}

func TestGetReturnsInjectedBuildVars(t *testing.T) {
	setBuildVars(t, "1.4.2", "abc1234", "2026-09-10T08:00:00Z")

	got := Get()

	want := Info{
		Version:   "1.4.2",
		Commit:    "abc1234",
		Date:      "2026-09-10T08:00:00Z",
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
	if got != want {
		t.Errorf("Get() = %+v, want %+v", got, want)
	}
}

func TestGetNeverReturnsEmptyFields(t *testing.T) {
	// 未注入 -ldflags（例如直接 go run）时必须回落到占位值，
	// 否则 /versionz 与启动日志会出现空字段，无法判断线上跑的是哪个版本。
	setBuildVars(t, "dev", "none", "unknown")

	got := Get()

	fields := []struct {
		name  string
		value string
	}{
		{"Version", got.Version},
		{"Commit", got.Commit},
		{"Date", got.Date},
		{"GoVersion", got.GoVersion},
		{"Platform", got.Platform},
	}
	for _, field := range fields {
		if strings.TrimSpace(field.value) == "" {
			t.Errorf("%s = %q, 不应为空", field.name, field.value)
		}
	}
}

func TestInfoStringFormatsAllFields(t *testing.T) {
	tests := []struct {
		name string
		info Info
		want string
	}{
		{
			name: "构建期注入了完整信息",
			info: Info{Version: "1.0.0", Commit: "deadbeef", Date: "2026-09-10", GoVersion: "go1.26.1", Platform: "linux/amd64"},
			want: "version=1.0.0 commit=deadbeef date=2026-09-10 go=go1.26.1 platform=linux/amd64",
		},
		{
			name: "开发态默认值",
			info: Info{Version: "dev", Commit: "none", Date: "unknown", GoVersion: "go1.26.1", Platform: "windows/amd64"},
			want: "version=dev commit=none date=unknown go=go1.26.1 platform=windows/amd64",
		},
		{
			name: "零值不 panic",
			info: Info{},
			want: "version= commit= date= go= platform=",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.info.String()
			if got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
			// 该字符串会直接写进启动日志，必须保持单行。
			if strings.ContainsAny(got, "\r\n") {
				t.Errorf("String() = %q, 含换行符，日志需要单行输出", got)
			}
		})
	}
}
