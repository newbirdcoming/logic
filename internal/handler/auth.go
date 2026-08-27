package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lianxi/logic/internal/middleware"
	"github.com/lianxi/logic/internal/service"
	"github.com/lianxi/logic/internal/store"
	"go.uber.org/zap"
)

type AuthHandler struct {
	auth   *service.AuthService
	logger *zap.Logger
}

func NewAuthHandler(auth *service.AuthService, log *zap.Logger) *AuthHandler {
	return &AuthHandler{auth: auth, logger: log}
}

type registerReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type loginReq struct {
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required"`
	DeviceName string `json:"device_name"`
}

type refreshReq struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type changePasswordReq struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	user, err := h.auth.Register(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{
		"id":       user.ID,
		"username": user.Username,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	deviceName := req.DeviceName
	if deviceName == "" {
		deviceName = "unknown"
	}
	pair, user, err := h.auth.Login(c.Request.Context(), req.Username, req.Password, service.DeviceInfo{
		DeviceName: deviceName,
		UserAgent:  c.Request.UserAgent(),
		IP:         c.ClientIP(),
	})
	if err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
		},
		"tokens": pair,
	})
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req refreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	pair, err := h.auth.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, pair)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	claims := middleware.MustClaims(c)
	if err := h.auth.Logout(c.Request.Context(), claims.UserID, claims.SessionID); err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{"message": "logged out"})
}

func (h *AuthHandler) LogoutAll(c *gin.Context) {
	claims := middleware.MustClaims(c)
	if err := h.auth.LogoutAll(c.Request.Context(), claims.UserID); err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{"message": "logged out from all devices"})
}

func (h *AuthHandler) ListSessions(c *gin.Context) {
	claims := middleware.MustClaims(c)
	list, err := h.auth.ListSessions(c.Request.Context(), claims.UserID, claims.SessionID)
	if err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{"sessions": list})
}

func (h *AuthHandler) RevokeSession(c *gin.Context) {
	claims := middleware.MustClaims(c)
	sessionID := c.Param("id")
	if sessionID == "" {
		fail(c, http.StatusBadRequest, "session id required")
		return
	}
	if err := h.auth.RevokeSession(c.Request.Context(), claims.UserID, sessionID); err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{"message": "session revoked"})
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	claims := middleware.MustClaims(c)
	var req changePasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.auth.ChangePassword(c.Request.Context(), claims.UserID, req.OldPassword, req.NewPassword); err != nil {
		h.mapError(c, err)
		return
	}
	ok(c, gin.H{"message": "password changed, please login again"})
}

func (h *AuthHandler) Me(c *gin.Context) {
	claims := middleware.MustClaims(c)
	ok(c, gin.H{
		"id":         claims.UserID,
		"username":   claims.Username,
		"session_id": claims.SessionID,
		"ver":        claims.Version,
	})
}

func (h *AuthHandler) mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrInvalidToken), errors.Is(err, service.ErrSessionInactive):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrUsernameTaken):
		fail(c, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrNotFound):
		fail(c, http.StatusNotFound, "not found")
	default:
		h.logger.Error("request failed", zap.Error(err), zap.String("path", c.FullPath()))
		fail(c, http.StatusInternalServerError, "internal server error")
	}
}

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": data,
	})
}

func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{
		"code":    status,
		"message": msg,
	})
}
