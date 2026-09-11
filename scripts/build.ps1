# 编译 Windows 二进制到 bin\server.exe，并注入版本信息。
[CmdletBinding()]
param(
  [string]$Output = "bin/server.exe",
  [string]$Version = "dev",
  [string]$Commit = "none"
)

$ErrorActionPreference = "Stop"
Set-Location -Path (Split-Path -Parent $PSScriptRoot)

# Get-GitOutput 执行一条允许失败的 git 命令：成功时返回去掉首尾空白的第一行输出，失败返回 $null。
# 必须临时降级 $ErrorActionPreference——Windows PowerShell 5.1 在 "Stop" 下会把重定向的外部命令
# stderr 包装成 NativeCommandError 直接终止脚本；而读取 git 信息只是可选步骤，目录尚未 git init
# 或本机没有 git 时也必须照常编译，因此这里只以退出码判定成败。
function Get-GitOutput {
  param([Parameter(Mandatory)][string[]]$Arguments)

  $previousPreference = $ErrorActionPreference
  $ErrorActionPreference = "SilentlyContinue"
  try {
    $output = & git @Arguments 2>&1
    if ($LASTEXITCODE -ne 0) { return $null }
    # 2>&1 会把 stderr 混进结果，这里只保留真正的字符串行。
    $line = $output | Where-Object { $_ -is [string] } | Select-Object -First 1
    if ([string]::IsNullOrWhiteSpace($line)) { return $null }
    return $line.Trim()
  }
  finally {
    $ErrorActionPreference = $previousPreference
  }
}

if ($Version -eq "dev") {
  $gitDescribe = Get-GitOutput -Arguments @("describe", "--tags", "--always", "--dirty")
  if ($gitDescribe) { $Version = $gitDescribe }
}
if ($Commit -eq "none") {
  $gitCommit = Get-GitOutput -Arguments @("rev-parse", "--short", "HEAD")
  if ($gitCommit) { $Commit = $gitCommit }
}
$Date = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

$Module = "example.com/server"
$Pkg = "$Module/pkg/buildinfo"
$LdFlags = "-s -w -X $Pkg.Version=$Version -X $Pkg.Commit=$Commit -X $Pkg.Date=$Date"

New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Output) | Out-Null

Write-Host "==> 编译 $Output (version=$Version commit=$Commit)" -ForegroundColor Cyan
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags $LdFlags -o $Output ./cmd/server
if ($LASTEXITCODE -ne 0) { throw "编译失败" }
Write-Host "==> 完成" -ForegroundColor Green
