package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lianxi/logic/internal/config"
	"github.com/lianxi/logic/internal/model"
	"github.com/lianxi/logic/internal/store"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidToken       = errors.New("invalid token")
	ErrSessionInactive    = errors.New("session inactive")
	ErrUsernameTaken      = errors.New("username taken")
)

type AuthService struct {
	users    *store.Store
	sessions *store.SessionStore
	cfg      config.Config
	logger   *zap.Logger
}

func NewAuthService(users *store.Store, sessions *store.SessionStore, cfg config.Config, log *zap.Logger) *AuthService {
	return &AuthService{users: users, sessions: sessions, cfg: cfg, logger: log}
}

type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
	ExpiresAt    time.Time `json:"expires_at"`
	SessionID    string    `json:"session_id"`
}

type DeviceInfo struct {
	DeviceName string
	UserAgent  string
	IP         string
}

type AccessClaims struct {
	UserID    string `json:"uid"`
	SessionID string `json:"sid"`
	Version   int64  `json:"ver"`
	Username  string `json:"username"`
	jwt.RegisteredClaims
}

type SessionView struct {
	ID         string    `json:"id"`
	DeviceName string    `json:"device_name"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

func (a *AuthService) Register(ctx context.Context, username, password string) (*model.User, error) {
	if len(username) < 3 || len(password) < 6 {
		return nil, fmt.Errorf("%w: username>=3 and password>=6 required", ErrInvalidCredentials)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), a.cfg.BcryptCost)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	user := &model.User{
		ID:                 uuid.NewString(),
		Username:           username,
		PasswordHash:       string(hash),
		CredentialsVersion: 1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := a.users.CreateUser(ctx, user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	_ = a.sessions.SetVersion(ctx, user.ID, user.CredentialsVersion)
	a.logger.Info("user registered", zap.String("user_id", user.ID), zap.String("username", username))
	return user, nil
}

func (a *AuthService) Login(ctx context.Context, username, password string, device DeviceInfo) (*TokenPair, *model.User, error) {
	user, err := a.users.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, ErrInvalidCredentials
		}
		return nil, nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, nil, ErrInvalidCredentials
	}

	_ = a.sessions.SetVersion(ctx, user.ID, user.CredentialsVersion)

	pair, err := a.issueSession(ctx, user, device)
	if err != nil {
		return nil, nil, err
	}
	a.logger.Info("user login",
		zap.String("user_id", user.ID),
		zap.String("session_id", pair.SessionID),
		zap.String("device", device.DeviceName),
		zap.String("ip", device.IP),
	)
	return pair, user, nil
}

func (a *AuthService) Refresh(ctx context.Context, refreshToken string) (*TokenPair, error) {
	hash := hashToken(refreshToken)
	sess, err := a.sessions.GetSessionByRefreshHash(ctx, hash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}

	now := time.Now().UTC()
	if !sess.Active(now) {
		return nil, ErrSessionInactive
	}

	user, err := a.users.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}

	newRefresh, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	newHash := hashToken(newRefresh)
	expiresAt := now.Add(a.cfg.RefreshTokenTTL)
	ttl := a.cfg.RefreshTokenTTL

	if err := a.sessions.RotateRefresh(ctx, sess.ID, sess.RefreshHash, newHash, expiresAt, now, ttl); err != nil {
		if errors.Is(err, store.ErrUnauthorized) {
			_ = a.sessions.RevokeAllSessions(ctx, sess.UserID)
			a.logger.Warn("refresh token reuse detected", zap.String("session_id", sess.ID), zap.String("user_id", sess.UserID))
			return nil, ErrInvalidToken
		}
		return nil, err
	}

	access, exp, err := a.signAccess(user, sess.ID)
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  access,
		RefreshToken: newRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(a.cfg.AccessTokenTTL.Seconds()),
		ExpiresAt:    exp,
		SessionID:    sess.ID,
	}, nil
}

func (a *AuthService) Logout(ctx context.Context, userID, sessionID string) error {
	if err := a.sessions.RevokeSession(ctx, sessionID, userID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	}
	a.logger.Info("session logout", zap.String("user_id", userID), zap.String("session_id", sessionID))
	return nil
}

func (a *AuthService) LogoutAll(ctx context.Context, userID string) error {
	now := time.Now().UTC()
	ver, err := a.users.BumpCredentialsVersion(ctx, userID, now)
	if err != nil {
		return err
	}
	_ = a.sessions.SetVersion(ctx, userID, ver)
	if err := a.sessions.RevokeAllSessions(ctx, userID); err != nil {
		return err
	}
	a.logger.Info("logout all sessions", zap.String("user_id", userID), zap.Int64("ver", ver))
	return nil
}

func (a *AuthService) ListSessions(ctx context.Context, userID, currentSessionID string) ([]SessionView, error) {
	now := time.Now().UTC()
	list, err := a.sessions.ListActiveSessionsByUser(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	out := make([]SessionView, 0, len(list))
	for _, s := range list {
		out = append(out, SessionView{
			ID:         s.ID,
			DeviceName: s.DeviceName,
			UserAgent:  s.UserAgent,
			IP:         s.IP,
			CreatedAt:  s.CreatedAt,
			LastSeenAt: s.LastSeenAt,
			ExpiresAt:  s.ExpiresAt,
			Current:    s.ID == currentSessionID,
		})
	}
	return out, nil
}

func (a *AuthService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	if err := a.sessions.RevokeSession(ctx, sessionID, userID); err != nil {
		return err
	}
	a.logger.Info("session revoked", zap.String("user_id", userID), zap.String("session_id", sessionID))
	return nil
}

func (a *AuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	if len(newPassword) < 6 {
		return fmt.Errorf("%w: password>=6 required", ErrInvalidCredentials)
	}
	user, err := a.users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return ErrInvalidCredentials
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), a.cfg.BcryptCost)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	ver, err := a.users.UpdatePasswordAndBumpVersion(ctx, userID, string(hash), now)
	if err != nil {
		return err
	}
	_ = a.sessions.SetVersion(ctx, userID, ver)
	_ = a.sessions.RevokeAllSessions(ctx, userID)
	a.logger.Info("password changed, all sessions revoked",
		zap.String("user_id", userID),
		zap.Int64("credentials_version", ver),
	)
	return nil
}

// ParseAndValidateAccess verifies JWT, credentials version, and that the session still exists.
// Checking Redis session by sid makes single-device revoke take effect immediately
// (without a token blacklist); ver covers password-change / logout-all.
func (a *AuthService) ParseAndValidateAccess(ctx context.Context, tokenStr string) (*AccessClaims, error) {
	claims := &AccessClaims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(a.cfg.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	if claims.SessionID == "" || claims.UserID == "" {
		return nil, ErrInvalidToken
	}

	ver, err := a.sessions.GetVersion(ctx, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		ver, err = a.users.GetCredentialsVersion(ctx, claims.UserID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, ErrInvalidToken
			}
			return nil, err
		}
		_ = a.sessions.SetVersion(ctx, claims.UserID, ver)
	} else if err != nil {
		return nil, err
	}

	if claims.Version != ver {
		return nil, ErrInvalidToken
	}

	sess, err := a.sessions.GetSessionByID(ctx, claims.SessionID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	if sess.UserID != claims.UserID || !sess.Active(time.Now().UTC()) {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

func (a *AuthService) issueSession(ctx context.Context, user *model.User, device DeviceInfo) (*TokenPair, error) {
	now := time.Now().UTC()
	refresh, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	sess := &model.Session{
		ID:          uuid.NewString(),
		UserID:      user.ID,
		RefreshHash: hashToken(refresh),
		DeviceName:  device.DeviceName,
		UserAgent:   device.UserAgent,
		IP:          device.IP,
		ExpiresAt:   now.Add(a.cfg.RefreshTokenTTL),
		LastSeenAt:  now,
		CreatedAt:   now,
	}
	if err := a.sessions.CreateSession(ctx, sess, a.cfg.RefreshTokenTTL); err != nil {
		return nil, err
	}

	access, exp, err := a.signAccess(user, sess.ID)
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(a.cfg.AccessTokenTTL.Seconds()),
		ExpiresAt:    exp,
		SessionID:    sess.ID,
	}, nil
}

func (a *AuthService) signAccess(user *model.User, sessionID string) (string, time.Time, error) {
	exp := time.Now().UTC().Add(a.cfg.AccessTokenTTL)
	claims := AccessClaims{
		UserID:    user.ID,
		SessionID: sessionID,
		Version:   user.CredentialsVersion,
		Username:  user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ID:        uuid.NewString(),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(a.cfg.JWTSecret))
	return signed, exp, err
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
