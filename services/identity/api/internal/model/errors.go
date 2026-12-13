// Package model provides functionality for model.
package model

import (
	"errors"
)

var (
	ErrUserNotFound                = errors.New("user not found")
	ErrSessionNotFound             = errors.New("session not found")
	ErrInvalidCredentials          = errors.New("invalid email or password")
	ErrInvalidRefresh              = errors.New("invalid or expired refresh token")
	ErrAccountSuspended            = errors.New("account is suspended")
	ErrAccountPending              = errors.New("account email pending verification")
	ErrUserAlreadyExists           = errors.New("user already exists")
	ErrInvalidRole                 = errors.New("invalid role")
	ErrEmailRequired               = errors.New("email is required")
	ErrInvalidInput                = errors.New("invalid input")
	ErrForbidden                   = errors.New("forbidden")
	ErrCannotModifySelf            = errors.New("cannot modify self")
	ErrLastAdmin                   = errors.New("last active admin")
	ErrInvalidVerificationToken    = errors.New("invalid or expired verification token")
	ErrInvalidVerificationPassword = errors.New("invalid verification password")
	ErrVerificationCooldown        = errors.New("verification resend cooldown active")
	ErrVerificationDailyCap        = errors.New("verification daily cap reached")
)

const (
	MsgInvalidBody                 = "Invalid request body"
	MsgInvalidRole                 = "Role must be 'student'"
	MsgEmailPasswordReq            = "Email and password are required"
	MsgInvalidCredentials          = "Invalid email or password"
	MsgAccountSuspended            = "This account is suspended. Contact the administration."
	MsgAccountPending              = "Verify your email address before logging in."
	MsgRefreshTokenReq             = "Refresh token is required"
	MsgInvalidRefresh              = "The refresh token is no longer usable. Log in again."
	MsgUnauthorized                = "Authentication required"
	MsgInvalidAuthCtx              = "Invalid authentication context"
	MsgUserNotFound                = "User not found"
	MsgInternalError               = "An unexpected error occurred"
	MsgInvalidVerificationToken    = "The verification token is invalid, expired, or has already been used."
	MsgInvalidVerificationPassword = "The verification password is incorrect."
)

const (
	ErrCodeUserAlreadyExists           = "user_already_exists"
	ErrCodeInvalidCredentials          = "invalid_credentials"
	ErrCodeInvalidRole                 = "invalid_role"
	ErrCodeInvalidRefresh              = "invalid_refresh"
	ErrCodeAccountSuspended            = "account_suspended"
	ErrCodeAccountPending              = "account_pending_verification"
	ErrCodeValidationFailed            = "validation_failed"
	ErrCodeRateLimited                 = "rate_limited"
	ErrCodeUnauthorized                = "unauthorized"
	ErrCodeUserNotFound                = "user_not_found"
	ErrCodeSessionNotFound             = "session_not_found"
	ErrCodeInternalError               = "internal_error"
	ErrCodeForbidden                   = "forbidden"
	ErrCodeCannotModifySelf            = "cannot_modify_self"
	ErrCodeLastAdmin                   = "last_admin"
	ErrCodeInvalidVerificationToken    = "invalid_verification_token"
	ErrCodeInvalidVerificationPassword = "invalid_verification_password"
)

type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail,omitempty"`
	Instance  string `json:"instance,omitempty"`
	Code      string `json:"code,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

type ValidationProblem struct {
	Problem
	Errors []FieldError `json:"errors"`
}

type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}
