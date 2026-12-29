package config

import (
	"testing"
)

func clearConfig(t *testing.T) {
	t.Helper()
	for _,key:=range []string{"MYSQL_DSN","HTTP_ADDR","HTTP_PORT","HTTP_READ_TIMEOUT","HTTP_WRITE_TIMEOUT","HTTP_IDLE_TIMEOUT","HTTP_SHUTDOWN_TIMEOUT","JWT_SECRET","JWT_ISSUER","JWT_AUDIENCE","JWT_TTL","AUTO_MIGRATE"} { t.Setenv(key,"") }
}

func TestLoadRequiresDSN(t *testing.T) {
	clearConfig(t)
	if _,err:=Load();err==nil {t.Fatal("expected MYSQL_DSN requirement")}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	clearConfig(t); t.Setenv("MYSQL_DSN","user:pass@tcp(localhost:3306)/db"); t.Setenv("JWT_SECRET","0123456789abcdef0123456789abcdef"); t.Setenv("HTTP_PORT","70000")
	if _,err:=Load();err==nil {t.Fatal("expected invalid port")}
}

func TestLoadRejectsNonPositiveTimeout(t *testing.T) {
	clearConfig(t); t.Setenv("MYSQL_DSN","user:pass@tcp(localhost:3306)/db"); t.Setenv("JWT_SECRET","0123456789abcdef0123456789abcdef"); t.Setenv("HTTP_READ_TIMEOUT","0s")
	if _,err:=Load();err==nil {t.Fatal("expected non-positive timeout rejection")}
}

func TestLoadAcceptsValidConfig(t *testing.T) {
	clearConfig(t); t.Setenv("MYSQL_DSN","user:pass@tcp(localhost:3306)/db"); t.Setenv("JWT_SECRET","0123456789abcdef0123456789abcdef"); t.Setenv("HTTP_PORT","9090")
	cfg,err:=Load();if err!=nil {t.Fatal(err)}
	if cfg.Addr!=":9090" {t.Fatalf("addr=%q",cfg.Addr)}
}


func TestLoadCanDisableAutomaticMigrations(t *testing.T) {
	clearConfig(t)
	t.Setenv("MYSQL_DSN","user:pass@tcp(localhost:3306)/db")
	t.Setenv("JWT_SECRET","0123456789abcdef0123456789abcdef")
	t.Setenv("AUTO_MIGRATE","false")
	cfg,err:=Load()
	if err!=nil { t.Fatal(err) }
	if cfg.AutoMigrate { t.Fatal("AutoMigrate should be false") }
}
