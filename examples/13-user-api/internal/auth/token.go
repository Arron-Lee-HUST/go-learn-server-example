package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Claims struct {
	Subject string `json:"sub"`
	Issuer string `json:"iss"`
	Audience string `json:"aud"`
	IssuedAt int64 `json:"iat"`
	ExpiresAt int64 `json:"exp"`
}

type TokenManager struct { secret []byte; issuer, audience string; ttl time.Duration }

func NewTokenManager(secret []byte, issuer, audience string, ttl time.Duration) (*TokenManager,error) {
	if len(secret)<32 { return nil, errors.New("JWT secret must contain at least 32 bytes") }
	if issuer=="" || audience=="" || ttl<=0 { return nil, errors.New("JWT issuer, audience and positive TTL are required") }
	return &TokenManager{secret:append([]byte(nil),secret...),issuer:issuer,audience:audience,ttl:ttl},nil
}

func (m *TokenManager) Issue(userID int64, now time.Time) (string,error) {
	if userID<=0 { return "",errors.New("user id must be positive") }
	header,_:=json.Marshal(map[string]string{"alg":"HS256","typ":"JWT"})
	claims:=Claims{Subject:strconv.FormatInt(userID,10),Issuer:m.issuer,Audience:m.audience,IssuedAt:now.Unix(),ExpiresAt:now.Add(m.ttl).Unix()}
	payload,err:=json.Marshal(claims);if err!=nil{return "",err}
	unsigned:=base64.RawURLEncoding.EncodeToString(header)+"."+base64.RawURLEncoding.EncodeToString(payload)
	mac:=hmac.New(sha256.New,m.secret);_,_=mac.Write([]byte(unsigned))
	return unsigned+"."+base64.RawURLEncoding.EncodeToString(mac.Sum(nil)),nil
}

func (m *TokenManager) Verify(token string, now time.Time) (Claims,error) {
	var claims Claims
	parts:=strings.Split(token,".");if len(parts)!=3{return claims,errors.New("invalid token")}
	unsigned:=parts[0]+"."+parts[1]
	mac:=hmac.New(sha256.New,m.secret);_,_=mac.Write([]byte(unsigned))
	signature,err:=base64.RawURLEncoding.DecodeString(parts[2]);if err!=nil || !hmac.Equal(signature,mac.Sum(nil)){return claims,errors.New("invalid token signature")}
	headerBytes,err:=base64.RawURLEncoding.DecodeString(parts[0]);if err!=nil{return claims,errors.New("invalid token header")}
	var header map[string]string
	if json.Unmarshal(headerBytes,&header)!=nil || header["alg"]!="HS256" {return claims,errors.New("unsupported token algorithm")}
	payload,err:=base64.RawURLEncoding.DecodeString(parts[1]);if err!=nil{return claims,errors.New("invalid token payload")}
	if err:=json.Unmarshal(payload,&claims);err!=nil{return claims,errors.New("invalid token claims")}
	if claims.Issuer!=m.issuer || claims.Audience!=m.audience || claims.Subject=="" || claims.ExpiresAt<=now.Unix() || claims.IssuedAt>now.Add(time.Minute).Unix() {return Claims{},fmt.Errorf("token claims are invalid or expired")}
	return claims,nil
}
