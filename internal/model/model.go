package model

import "time"

type User struct {
	ID                  string
	Username            string
	PasswordHash        string
	CredentialsVersion  int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Session struct {
	ID           string
	UserID       string
	RefreshHash  string
	DeviceName   string
	UserAgent    string
	IP           string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	LastSeenAt   time.Time
	CreatedAt    time.Time
}

func (s Session) Active(now time.Time) bool {
	if s.RevokedAt != nil {
		return false
	}
	return s.ExpiresAt.After(now)
}
