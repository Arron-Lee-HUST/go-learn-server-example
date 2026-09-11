# 本地质量门禁：格式检查 + go vet + 竞态测试 + 覆盖率。
[CmdletBinding()]
param(
  [switch]$Fix,
  [double]$MinCoverage = 60
)

$ErrorActionPreference = "Stop"
Set-Location -Path (Split-Path -Parent $PSScriptRoot)

function Invoke-Step([string]$Name, [scriptblock]$Block) {
  Write-Host "==> $Name" -ForegroundColor Cyan
  & $Block
  if ($LASTEXITCODE -ne 0) { throw "$Name 失败" }
}

if ($Fix) {
  Invoke-Step "gofmt -w" { gofmt -w . }
}

Invoke-Step "gofmt -l" {
  $unformatted = gofmt -l .
  if ($unformatted) { Write-Host $unformatted -ForegroundColor Red; $global:LASTEXITCODE = 1 }
}
Invoke-Step "go vet" { go vet ./... }
function Test-RaceAvailable {
  # -race 依赖可用的 64 位 C 工具链；Windows 上若只装了 32 位 gcc 会构建失败。
  # 探测时 stderr 被重定向，而 Windows PowerShell 5.1 在 $ErrorActionPreference = "Stop" 下会把
  # 重定向的外部命令 stderr 包装成 NativeCommandError 直接终止脚本，使下面的降级分支永远走不到，
  # 所以这里临时降级错误偏好，仅以退出码判定（PowerShell 7 行为一致，不受影响）。
  $previousPreference = $ErrorActionPreference
  $ErrorActionPreference = "SilentlyContinue"
  try {
    $null = go test -race -count=1 -run "ZZZ_RaceProbe_Never_Matches" ./internal/model/ 2>&1
    return $LASTEXITCODE -eq 0
  }
  finally {
    $ErrorActionPreference = $previousPreference
  }
}

# 下面的 go 命令统一使用 "-flag value" 的空格写法，而不是 "-flag=value"。
# Windows PowerShell 5.1 解析原生命令参数时，会在 "=" 之后的第一个 "." 处截断参数：
# -coverprofile=coverage.out 被拆成 "-coverprofile=coverage" 与 ".out" 两个参数，前者把
# 覆盖率写进没有扩展名的 coverage 文件，后者被当成包路径；go test 依旧返回 0，于是脚本会在
# "测试全绿"的假象下因为读不到 coverage.out 而把覆盖率误判成 0。空格写法在 PowerShell 5.1
# 与 7+ 下行为一致，也不会像 --% 停止解析符那样吃掉后面的管道。
if (Test-RaceAvailable) {
  Invoke-Step "go test -race" {
    go test ./... -race -count 1 -covermode atomic -coverprofile coverage.out
  }
} else {
  Write-Host "==> 跳过 -race（当前环境缺少可用的 64 位 C 工具链）" -ForegroundColor Yellow
  Invoke-Step "go test" {
    go test ./... -count 1 -covermode set -coverprofile coverage.out
  }
}

Write-Host "==> 覆盖率汇总" -ForegroundColor Cyan
$line = go tool cover -func coverage.out | Select-Object -Last 1
Write-Host $line
$total = [double]((($line -split '\s+')[-1]) -replace '%','')
if ($total -lt $MinCoverage) { throw "覆盖率 $total% 低于阈值 $MinCoverage%" }
Write-Host "==> 全部通过 (覆盖率 $total%)" -ForegroundColor Green
