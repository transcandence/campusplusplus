package mailer

import (
	"context"
	"time"
)

type VerificationEmail struct {
	To        string
	Name      string
	VerifyURL string
	ExpiresIn time.Duration
}

type EmailSender interface {
	SendVerificationEmail(ctx context.Context, msg VerificationEmail) error
}
