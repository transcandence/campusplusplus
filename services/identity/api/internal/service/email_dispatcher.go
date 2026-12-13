package service

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/transcandence/campusplusplus/services/identity/api/internal/mailer"
)

var defaultRetryBackoffs = []time.Duration{time.Second, 3 * time.Second}

type EmailDispatcher struct {
	sender   mailer.EmailSender
	timeout  time.Duration
	wg       sync.WaitGroup
	backoffs []time.Duration
}

func NewEmailDispatcher(sender mailer.EmailSender, timeout time.Duration) *EmailDispatcher {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &EmailDispatcher{sender: sender, timeout: timeout, backoffs: defaultRetryBackoffs}
}

func (d *EmailDispatcher) SendAsync(msg mailer.VerificationEmail) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()

		for attempt := 0; ; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
			err := d.sender.SendVerificationEmail(ctx, msg)
			cancel()

			if err == nil {
				return
			}
			if attempt == len(d.backoffs) {
				log.Printf("verification email send failed after %d attempts: to_domain=%s err=%v",
					attempt+1, emailDomain(msg.To), err)
				return
			}
			time.Sleep(d.backoffs[attempt])
		}
	}()
}

func (d *EmailDispatcher) Wait() {
	d.wg.Wait()
}

func emailDomain(email string) string {
	i := strings.LastIndexByte(email, '@')
	if i < 0 {
		return "unknown"
	}
	return email[i+1:]
}
