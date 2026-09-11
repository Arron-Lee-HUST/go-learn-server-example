# 以开发模式启动服务（彩色文本日志 + debug 级别）。
[CmdletBinding()]
param(
  [int]$Port = 8080,
  [string]$LogLevel = "debug"
)

$ErrorActionPreference = "Stop"
Set-Location -Path (Split-Path -Parent $PSScriptRoot)

$env:APP_ENV = "development"
$env:APP_DEBUG = "true"
$env:LOG_LEVEL = $LogLevel
$env:LOG_FORMAT = "text"
$env:SERVER_HOST = "127.0.0.1"
$env:SERVER_PORT = "$Port"
$env:CORS_ALLOWED_ORIGINS = "*"

Write-Host "==> http://127.0.0.1:$Port  (Ctrl+C 退出)" -ForegroundColor Cyan
go run ./cmd/server
