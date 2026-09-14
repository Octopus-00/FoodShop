package passwordtokens

import (
	"context"
	"errors"
	"time"
)

type Purpose string

const (
	PurposeInvitation Purpose = "INVITATION"
	PurposeReset      Purpose = "RESET"

	InvitationLifetime = 48 * time.Hour
	ResetLifetime      = 30 * time.Minute
	TerminalLifetime   = 15 * time.Minute
)

type EventType string

const (
	EventInvitationCreated  EventType = "PASSWORD_INVITATION_CREATED"
	EventInvitationConsumed EventType = "PASSWORD_INVITATION_CONSUMED"
	EventResetRequested     EventType = "PASSWORD_RESET_REQUESTED"
	EventResetCompleted     EventType = "PASSWORD_RESET_COMPLETED"
	EventAdminReset         EventType = "ADMIN_PASSWORD_RESET_TRIGGERED"
	EventTerminalReset      EventType = "TERMINAL_PASSWORD_RESET_TRIGGERED"
)

var (
	ErrInvalidToken       = errors.New("invalid or expired password token")
	ErrTargetNotFound     = errors.New("password token target not found")
	ErrTargetInactive     = errors.New("password token target inactive")
	ErrTargetForbidden    = errors.New("password token target forbidden")
	ErrPasswordAlreadySet = errors.New("password already set")
	ErrPasswordNotSet     = errors.New("password not set")
	ErrIssueForbidden     = errors.New("password token issue forbidden")
)

type PasswordToken struct {
	ID                int64
	UserID            int64
	Purpose           Purpose
	TokenHash         []byte `json:"-"`
	EmailAtIssue      string
	CreatedAt         time.Time
	ExpiresAt         time.Time
	ConsumedAt        *time.Time
	RevokedAt         *time.Time
	InitiatedByUserID *int64
	RecipientName     string
}

type IssuedToken struct {
	RawToken string `json:"-"`
	Token    PasswordToken
}

type Actor struct {
	UserID int64
	Role   string
}

type IssueParams struct {
	UserID            int64
	Purpose           Purpose
	TokenHash         []byte `json:"-"`
	Lifetime          time.Duration
	InitiatedByUserID *int64
	EventType         EventType
}

type ConsumeParams struct {
	Purpose      Purpose
	TokenHash    []byte `json:"-"`
	PasswordHash string `json:"-"`
	EventType    EventType
}

type Store interface {
	Issue(ctx context.Context, params IssueParams) (PasswordToken, error)
	Consume(ctx context.Context, params ConsumeParams) error
	Revoke(ctx context.Context, tokenID int64) error
}
