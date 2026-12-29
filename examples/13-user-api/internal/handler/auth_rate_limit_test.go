package handler

import (
	"testing"
	"time"
)

func TestLoginLimiterAllowsFiveThenBlocksUntilWindowExpires(t *testing.T) {
	limiter:=newLoginLimiter(5,time.Minute)
	now:=time.Date(2026,12,29,8,0,0,0,time.UTC)
	for i:=0;i<5;i++ { if !limiter.allow("192.0.2.1",now) { t.Fatalf("attempt %d unexpectedly blocked",i+1) } }
	if limiter.allow("192.0.2.1",now) { t.Fatal("sixth attempt should be blocked") }
	if !limiter.allow("192.0.2.1",now.Add(time.Minute+time.Second)) { t.Fatal("attempt should be allowed after window expires") }
	if !limiter.allow("192.0.2.2",now) { t.Fatal("different client key should have an independent limit") }
}
