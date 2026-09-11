// Package buildinfo 保存构建期注入的版本元信息，供健康检查、日志与页面展示使用。
package buildinfo

import (
	"fmt"
	"runtime"
)

// 以下变量在构建时通过 -ldflags "-X example.com/server/pkg/buildinfo.Version=..." 注入，
// 未注入时保持默认值，保证 go run 也能正常工作。
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// Info 是一次构建的元信息快照。
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	GoVersion string `json:"go_version"`
	Platform  string `json:"platform"`
}

// Get 返回当前二进制对应的构建信息。
func Get() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
}

// String 返回便于写入日志的单行描述。
func (i Info) String() string {
	return fmt.Sprintf("version=%s commit=%s date=%s go=%s platform=%s",
		i.Version, i.Commit, i.Date, i.GoVersion, i.Platform)
}
