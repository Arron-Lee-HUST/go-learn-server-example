package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr, DSN, JWTSecret, JWTIssuer, JWTAudience string
	AutoMigrate bool
	ReadTimeout, WriteTimeout, IdleTimeout, ShutdownTimeout, JWTTTL time.Duration
}

func Load() (Config,error) {
	cfg:=Config{
		Addr:env("HTTP_ADDR",":8080"), DSN:os.Getenv("MYSQL_DSN"),
		JWTSecret:os.Getenv("JWT_SECRET"), JWTIssuer:env("JWT_ISSUER","user-api"), AutoMigrate:env("AUTO_MIGRATE","true")!="false",
		JWTAudience:env("JWT_AUDIENCE","user-api-client"),
		ReadTimeout:5*time.Second, WriteTimeout:10*time.Second, IdleTimeout:60*time.Second,
		ShutdownTimeout:10*time.Second, JWTTTL:15*time.Minute,
	}
	if cfg.DSN=="" {return Config{},errors.New("MYSQL_DSN is required")}
	if len(cfg.JWTSecret)<32 {return Config{},errors.New("JWT_SECRET must contain at least 32 bytes")}
	if raw:=os.Getenv("HTTP_READ_TIMEOUT");raw!="" {d,err:=time.ParseDuration(raw);if err!=nil{return Config{},err};cfg.ReadTimeout=d}
	if raw:=os.Getenv("HTTP_WRITE_TIMEOUT");raw!="" {d,err:=time.ParseDuration(raw);if err!=nil{return Config{},err};cfg.WriteTimeout=d}
	if raw:=os.Getenv("HTTP_IDLE_TIMEOUT");raw!="" {d,err:=time.ParseDuration(raw);if err!=nil{return Config{},err};cfg.IdleTimeout=d}
	if raw:=os.Getenv("HTTP_SHUTDOWN_TIMEOUT");raw!="" {d,err:=time.ParseDuration(raw);if err!=nil{return Config{},err};cfg.ShutdownTimeout=d}
	if raw:=os.Getenv("JWT_TTL");raw!="" {d,err:=time.ParseDuration(raw);if err!=nil{return Config{},err};cfg.JWTTTL=d}
	if raw:=os.Getenv("HTTP_PORT");raw!="" {port,err:=strconv.Atoi(raw);if err!=nil||port<1||port>65535{return Config{},errors.New("HTTP_PORT must be between 1 and 65535")};cfg.Addr=":"+raw}
	for name,value:=range map[string]time.Duration{
		"HTTP_READ_TIMEOUT":cfg.ReadTimeout,"HTTP_WRITE_TIMEOUT":cfg.WriteTimeout,
		"HTTP_IDLE_TIMEOUT":cfg.IdleTimeout,"HTTP_SHUTDOWN_TIMEOUT":cfg.ShutdownTimeout,"JWT_TTL":cfg.JWTTTL,
	}{if value<=0{return Config{},errors.New(name+" must be greater than zero")}}
	if strings.TrimSpace(cfg.Addr)=="" {return Config{},errors.New("HTTP_ADDR must not be empty")}
	return cfg,nil
}

func env(key,fallback string)string{if value:=os.Getenv(key);value!=""{return value};return fallback}
