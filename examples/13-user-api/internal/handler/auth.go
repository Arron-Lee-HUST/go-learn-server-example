package handler

import (
	"errors"
	"net/http"
	"strings"
	"strconv"
	"time"

	"example.com/user-api/internal/auth"
	"github.com/gin-gonic/gin"
)

type AuthHandler struct { service *auth.Service }
func NewAuthHandler(service *auth.Service)*AuthHandler{return &AuthHandler{service:service}}

type credentialsRequest struct { Name string `json:"name"`; Email string `json:"email"`; Password string `json:"password"` }

func(h *AuthHandler)Register(r *gin.Engine){
	r.POST("/api/v1/auth/register",h.register)
	r.POST("/api/v1/auth/login",h.login)
}
func(h *AuthHandler)register(c *gin.Context){
	var req credentialsRequest
	if err:=c.ShouldBindJSON(&req);err!=nil{bindError(c,err);return}
	user,token,err:=h.service.Register(c.Request.Context(),req.Name,req.Email,req.Password)
	if errors.Is(err,auth.ErrEmailExists){fail(c,http.StatusConflict,"EMAIL_EXISTS","email already exists");return}
	if errors.Is(err,auth.ErrInvalidRegistration){fail(c,http.StatusUnprocessableEntity,"INVALID_REGISTRATION","registration data is invalid");return}; if err!=nil{fail(c,http.StatusInternalServerError,"INTERNAL_ERROR","internal server error");return}
	c.JSON(http.StatusCreated,gin.H{"data":user,"access_token":token,"token_type":"Bearer"})
}
func(h *AuthHandler)login(c *gin.Context){
	var req credentialsRequest
	if err:=c.ShouldBindJSON(&req);err!=nil{bindError(c,err);return}
	user,token,err:=h.service.Login(c.Request.Context(),req.Email,req.Password)
	if errors.Is(err,auth.ErrInvalidCredentials){fail(c,http.StatusUnauthorized,"INVALID_CREDENTIALS","email or password is incorrect");return}; if err!=nil{fail(c,http.StatusInternalServerError,"INTERNAL_ERROR","internal server error");return}
	c.JSON(http.StatusOK,gin.H{"data":user,"access_token":token,"token_type":"Bearer"})
}

func AuthRequired(tokens *auth.TokenManager)gin.HandlerFunc{
	return func(c *gin.Context){
		parts:=strings.Fields(c.GetHeader("Authorization"))
		if len(parts)!=2 || !strings.EqualFold(parts[0],"Bearer"){fail(c,http.StatusUnauthorized,"UNAUTHENTICATED","bearer token required");c.Abort();return}
		claims,err:=tokens.Verify(parts[1],time.Now())
		if err!=nil{fail(c,http.StatusUnauthorized,"INVALID_TOKEN","token is invalid or expired");c.Abort();return}
		id,err:=strconv.ParseInt(claims.Subject,10,64)
		if err!=nil || id<=0{fail(c,http.StatusUnauthorized,"INVALID_TOKEN","token is invalid or expired");c.Abort();return}
		c.Set("user_id",id)
		c.Next()
	}
}

func requireOwner(c *gin.Context)bool{
	actor,ok:=c.Get("user_id");actorID,typeOK:=actor.(int64);if !ok || !typeOK{fail(c,http.StatusUnauthorized,"UNAUTHENTICATED","authentication required");return false}
	owner,err:=strconv.ParseInt(c.Param("id"),10,64)
	if err!=nil || owner<=0 || owner!=actorID{fail(c,http.StatusNotFound,"USER_NOT_FOUND","user not found");return false}
	return true
}
