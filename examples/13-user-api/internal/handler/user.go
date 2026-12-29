package handler

import (
	"errors"
	"net/http"
	"strconv"

	"example.com/user-api/internal/service"
	"example.com/user-api/internal/auth"
	"github.com/gin-gonic/gin"
)

type UserHandler struct { users *service.UserService; tokens *auth.TokenManager }
func NewUserHandler(users *service.UserService, tokens *auth.TokenManager) *UserHandler { return &UserHandler{users:users,tokens:tokens} }

type userRequest struct {
	Name string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required"`
}

type errorResponse struct { Code string `json:"code"`; Message string `json:"message"` }
func fail(c *gin.Context, status int, code, message string) { c.JSON(status, errorResponse{Code:code, Message:message}) }

func bindError(c *gin.Context, err error) {
 var maxErr *http.MaxBytesError
 if errors.As(err, &maxErr) { fail(c, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "request body exceeds 1 MiB"); return }
 fail(c, http.StatusBadRequest, "INVALID_REQUEST", "request body is invalid")
}

func (h *UserHandler) Register(r *gin.Engine) {
	api := r.Group("/api/v1")
	api.Use(AuthRequired(h.tokens))
	// User records are private: clients can only read, update or delete their own account.
	api.GET("/users/:id", h.Get)
	api.PUT("/users/:id", h.Update)
	api.DELETE("/users/:id", h.Delete)
}

func (h *UserHandler) Create(c *gin.Context) {
	var req userRequest
	if err := c.ShouldBindJSON(&req); err != nil { bindError(c, err); return }
	user, err := h.users.Create(c.Request.Context(), req.Name, req.Email)
	if errors.Is(err, service.ErrInvalidUser) { fail(c, http.StatusUnprocessableEntity, "INVALID_USER", "user data is invalid"); return }
	if errors.Is(err, service.ErrEmailExists) { fail(c, http.StatusConflict, "EMAIL_EXISTS", "email already exists"); return }
	if err != nil { fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"); return }
	c.JSON(http.StatusCreated, gin.H{"data":user})
}

func (h *UserHandler) List(c *gin.Context) {
	page, errPage := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, errSize := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	if errPage != nil || errSize != nil { fail(c, http.StatusBadRequest, "INVALID_PAGINATION", "page and page_size must be integers"); return }
	if page < 1 { page = 1 }
	if size < 1 { size = 10 }
	if size > 100 { size = 100 }
	if page > int(^uint(0)>>1)/size { fail(c, http.StatusBadRequest, "INVALID_PAGINATION", "requested page is too large"); return }
	users, total, err := h.users.List(c.Request.Context(), page, size)
	if err != nil { fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"); return }
	c.JSON(http.StatusOK, gin.H{"data":users, "page":page, "page_size":size, "total":total})
}

func (h *UserHandler) Get(c *gin.Context) {
	if !requireOwner(c) { return }
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 { fail(c, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer"); return }
	user, err := h.users.Get(c.Request.Context(), id)
	if errors.Is(err, service.ErrNotFound) { fail(c, http.StatusNotFound, "USER_NOT_FOUND", "user not found"); return }
	if err != nil { fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"); return }
	c.JSON(http.StatusOK, gin.H{"data":user})
}

func (h *UserHandler) Update(c *gin.Context) {
	if !requireOwner(c) { return }
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 { fail(c, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer"); return }
	var req userRequest
	if err := c.ShouldBindJSON(&req); err != nil { fail(c, http.StatusBadRequest, "INVALID_REQUEST", "name and email are required"); return }
	user, err := h.users.Update(c.Request.Context(), id, req.Name, req.Email)
	if errors.Is(err, service.ErrInvalidUser) { fail(c, http.StatusUnprocessableEntity, "INVALID_USER", "user data is invalid"); return }
	if errors.Is(err, service.ErrNotFound) { fail(c, http.StatusNotFound, "USER_NOT_FOUND", "user not found"); return }
	if errors.Is(err, service.ErrEmailExists) { fail(c, http.StatusConflict, "EMAIL_EXISTS", "email already exists"); return }
	if err != nil { fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"); return }
	c.JSON(http.StatusOK, gin.H{"data":user})
}

func (h *UserHandler) Delete(c *gin.Context) {
	if !requireOwner(c) { return }
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 { fail(c, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer"); return }
	if err := h.users.Delete(c.Request.Context(), id); errors.Is(err, service.ErrNotFound) { fail(c, http.StatusNotFound, "USER_NOT_FOUND", "user not found"); return } else if err != nil { fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"); return }
	c.Status(http.StatusNoContent)
}
