package auth

import (
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash,err:=HashPassword("correct-horse-battery-staple")
	if err!=nil {t.Fatal(err)}
	if hash=="correct-horse-battery-staple" || !VerifyPassword(hash,"correct-horse-battery-staple") {t.Fatal("password hash verification failed")}
	if VerifyPassword(hash,"incorrect-password") {t.Fatal("incorrect password accepted")}
	if _,err:=HashPassword("short");err==nil {t.Fatal("short password accepted")}
}

func TestTokenIssueVerifyAndExpiry(t *testing.T) {
	manager,err:=NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"user-api","user-api-client",time.Minute)
	if err!=nil {t.Fatal(err)}
	now:=time.Unix(1_800_000_000,0)
	token,err:=manager.Issue(42,now);if err!=nil {t.Fatal(err)}
	claims,err:=manager.Verify(token,now);if err!=nil {t.Fatal(err)}
	if claims.Subject!="42" {t.Fatalf("subject=%q",claims.Subject)}
	if _,err:=manager.Verify(token,now.Add(2*time.Minute));err==nil {t.Fatal("expired token accepted")}
	if _,err:=NewTokenManager([]byte("too-short"),"issuer","audience",time.Minute);err==nil {t.Fatal("weak secret accepted")}
}

func TestTokenTamperingRejected(t *testing.T) {
	manager,_:=NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"issuer","audience",time.Hour)
	token,_:=manager.Issue(7,time.Now())
	if _,err:=manager.Verify(token+"x",time.Now());err==nil {t.Fatal("tampered token accepted")}
}
