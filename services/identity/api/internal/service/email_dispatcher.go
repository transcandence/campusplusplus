package service

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/transcandence/campusplusplus/services/identity/api/internal/mailer"
)

type EmailDispatcher struct {
	sender  mailer.EmailSender
	timeout time.Duration
	wg      sync.WaitGroup
}

func NewEmailDispatcher(sender mailer.EmailSender, timeout time.Duration) *EmailDispatcher {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &EmailDispatcher{sender: sender, timeout: timeout}
}

func (d *EmailDispatcher) SendAsync(msg mailer.VerificationEmail) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
		defer cancel()
		if err := d.sender.SendVerificationEmail(ctx, msg); err != nil {
			log.Printf("verification email send failed: to_domain=%s err=%v", emailDomain(msg.To), err)
			return
		}
	}()
}

func (d *EmailDispatcher) Wait() {
	d.wg.Wait()
}

func emailDomain(email string) string {
	for i := len(email) - 1; i >= 0; i-- {
		if email[i] == '@' {
			return email[i+1:]
		}
	}
	return "unknown"
}
