package partnerkeys

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const emptySetConfirmations = 2

type Fetcher interface {
	Fetch(ctx context.Context, etag string) (Set, error)
}

type Poller struct {
	fetcher  Fetcher
	snapshot *Snapshot
	interval time.Duration
	logger   *slog.Logger
	now      func() time.Time

	etag        string
	emptyStreak int
}

func NewPoller(fetcher Fetcher, snapshot *Snapshot, interval time.Duration, logger *slog.Logger) *Poller {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Poller{
		fetcher:  fetcher,
		snapshot: snapshot,
		interval: interval,
		logger:   logger,
		now:      time.Now,
	}
}

func (p *Poller) Run(ctx context.Context) {
	p.Refresh(ctx)

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.Refresh(ctx)
		}
	}
}

func (p *Poller) Refresh(ctx context.Context) {
	set, err := p.fetcher.Fetch(ctx, p.etag)

	switch {
	case errors.Is(err, ErrNotModified):
		p.snapshot.Touch(p.now())
		keysetRefreshTotal.WithLabelValues("not_modified").Inc()
	case err != nil:
		keysetRefreshTotal.WithLabelValues("error").Inc()
		p.logger.Error("partner key set refresh failed", "error", err.Error())
	case !p.admit(set.Entries):
		keysetRefreshTotal.WithLabelValues("rejected_empty").Inc()
	default:
		p.apply(set)
		keysetRefreshTotal.WithLabelValues("ok").Inc()
	}

	p.observe()
}

func (p *Poller) apply(set Set) {
	keys := make(map[string]KeyInfo, len(set.Entries))
	for _, entry := range set.Entries {
		keys[entry.KeyHash] = KeyInfo{
			CompanyID: entry.CompanyID,
			CampusID:  entry.CampusID,
			KeyID:     entry.KeyID,
		}
	}
	p.snapshot.Replace(keys, p.now())
	if set.ETag != "" {
		p.etag = set.ETag
	}
}

func (p *Poller) admit(entries []Entry) bool {
	if len(entries) > 0 {
		p.emptyStreak = 0
		return true
	}
	if p.snapshot.Len() == 0 {
		return true
	}

	p.emptyStreak++
	if p.emptyStreak < emptySetConfirmations {
		p.logger.Warn(
			"identity returned an empty partner key set; keeping the previous snapshot until the next poll",
			"empty_streak", p.emptyStreak,
		)
		return false
	}

	p.logger.Error(
		"identity still returns an empty partner key set; replacing the previous snapshot",
		"empty_streak", p.emptyStreak,
	)
	return true
}

func (p *Poller) observe() {
	if !p.snapshot.Synced() {
		return
	}
	keysetEntries.Set(float64(p.snapshot.Len()))
	keysetAgeSeconds.Set(p.snapshot.Age(p.now()).Seconds())
}
