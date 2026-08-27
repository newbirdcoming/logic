package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/lianxi/logic/internal/model"
	"github.com/redis/go-redis/v9"
)

// SessionStore keeps sessions and credentials_version cache in Redis.
type SessionStore struct {
	rdb *redis.Client
}

func OpenRedis(addr, password string, db int) (*SessionStore, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &SessionStore{rdb: rdb}, nil
}

func (s *SessionStore) Close() error {
	return s.rdb.Close()
}

func verKey(userID string) string          { return "auth:ver:" + userID }
func sessionKey(sessionID string) string   { return "auth:session:" + sessionID }
func refreshKey(hash string) string        { return "auth:refresh:" + hash }
func userSessionsKey(userID string) string { return "auth:user_sessions:" + userID }

func (s *SessionStore) SetVersion(ctx context.Context, userID string, ver int64) error {
	return s.rdb.Set(ctx, verKey(userID), ver, 0).Err()
}

func (s *SessionStore) GetVersion(ctx context.Context, userID string) (int64, error) {
	val, err := s.rdb.Get(ctx, verKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(val, 10, 64)
}

type redisSession struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	RefreshHash string    `json:"refresh_hash"`
	DeviceName  string    `json:"device_name"`
	UserAgent   string    `json:"user_agent"`
	IP          string    `json:"ip"`
	ExpiresAt   time.Time `json:"expires_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *SessionStore) CreateSession(ctx context.Context, sess *model.Session, ttl time.Duration) error {
	payload, err := json.Marshal(redisSession{
		ID:          sess.ID,
		UserID:      sess.UserID,
		RefreshHash: sess.RefreshHash,
		DeviceName:  sess.DeviceName,
		UserAgent:   sess.UserAgent,
		IP:          sess.IP,
		ExpiresAt:   sess.ExpiresAt.UTC(),
		LastSeenAt:  sess.LastSeenAt.UTC(),
		CreatedAt:   sess.CreatedAt.UTC(),
	})
	if err != nil {
		return err
	}

	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, sessionKey(sess.ID), payload, ttl)
	pipe.Set(ctx, refreshKey(sess.RefreshHash), sess.ID, ttl)
	pipe.SAdd(ctx, userSessionsKey(sess.UserID), sess.ID)
	pipe.Expire(ctx, userSessionsKey(sess.UserID), ttl)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *SessionStore) GetSessionByID(ctx context.Context, id string) (*model.Session, error) {
	raw, err := s.rdb.Get(ctx, sessionKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return decodeSession(raw)
}

func (s *SessionStore) GetSessionByRefreshHash(ctx context.Context, hash string) (*model.Session, error) {
	sid, err := s.rdb.Get(ctx, refreshKey(hash)).Result()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.GetSessionByID(ctx, sid)
}

func (s *SessionStore) ListActiveSessionsByUser(ctx context.Context, userID string, now time.Time) ([]model.Session, error) {
	ids, err := s.rdb.SMembers(ctx, userSessionsKey(userID)).Result()
	if err != nil {
		return nil, err
	}
	out := make([]model.Session, 0, len(ids))
	for _, id := range ids {
		sess, err := s.GetSessionByID(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				_ = s.rdb.SRem(ctx, userSessionsKey(userID), id).Err()
				continue
			}
			return nil, err
		}
		if !sess.Active(now) {
			_ = s.RevokeSession(ctx, sess.ID, userID)
			continue
		}
		out = append(out, *sess)
	}
	return out, nil
}

func (s *SessionStore) RotateRefresh(ctx context.Context, sessionID, oldHash, newHash string, expiresAt, now time.Time, ttl time.Duration) error {
	sess, err := s.GetSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	if sess.RefreshHash != oldHash || !sess.Active(now) {
		return ErrUnauthorized
	}

	sess.RefreshHash = newHash
	sess.ExpiresAt = expiresAt.UTC()
	sess.LastSeenAt = now.UTC()

	payload, err := json.Marshal(redisSession{
		ID:          sess.ID,
		UserID:      sess.UserID,
		RefreshHash: sess.RefreshHash,
		DeviceName:  sess.DeviceName,
		UserAgent:   sess.UserAgent,
		IP:          sess.IP,
		ExpiresAt:   sess.ExpiresAt,
		LastSeenAt:  sess.LastSeenAt,
		CreatedAt:   sess.CreatedAt.UTC(),
	})
	if err != nil {
		return err
	}

	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, refreshKey(oldHash))
	pipe.Set(ctx, sessionKey(sessionID), payload, ttl)
	pipe.Set(ctx, refreshKey(newHash), sessionID, ttl)
	pipe.Expire(ctx, userSessionsKey(sess.UserID), ttl)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *SessionStore) RevokeSession(ctx context.Context, sessionID, userID string) error {
	sess, err := s.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if sess.UserID != userID {
		return ErrNotFound
	}

	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, sessionKey(sessionID))
	pipe.Del(ctx, refreshKey(sess.RefreshHash))
	pipe.SRem(ctx, userSessionsKey(userID), sessionID)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *SessionStore) RevokeAllSessions(ctx context.Context, userID string) error {
	ids, err := s.rdb.SMembers(ctx, userSessionsKey(userID)).Result()
	if err != nil {
		return err
	}
	pipe := s.rdb.TxPipeline()
	for _, id := range ids {
		raw, err := s.rdb.Get(ctx, sessionKey(id)).Bytes()
		if err == nil {
			if sess, decErr := decodeSession(raw); decErr == nil {
				pipe.Del(ctx, refreshKey(sess.RefreshHash))
			}
		}
		pipe.Del(ctx, sessionKey(id))
	}
	pipe.Del(ctx, userSessionsKey(userID))
	_, err = pipe.Exec(ctx)
	return err
}

func decodeSession(raw []byte) (*model.Session, error) {
	var rs redisSession
	if err := json.Unmarshal(raw, &rs); err != nil {
		return nil, err
	}
	return &model.Session{
		ID:          rs.ID,
		UserID:      rs.UserID,
		RefreshHash: rs.RefreshHash,
		DeviceName:  rs.DeviceName,
		UserAgent:   rs.UserAgent,
		IP:          rs.IP,
		ExpiresAt:   rs.ExpiresAt,
		LastSeenAt:  rs.LastSeenAt,
		CreatedAt:   rs.CreatedAt,
	}, nil
}
