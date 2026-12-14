package partnerkeys

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// emptySetConfirmations is how many consecutive empty key sets are required
// before the poller replaces a non-empty snapshot with an empty one. Revoking
// every key is legitimate, but it is also what a broken query or a bad deploy
// returns, and an empty snapshot 401s every partner.
const emptySetConfirmations = 2

// Fetcher is the subset of *Client the poller needs.
type Fetcher interface {
	Fetch(ctx context.Context, etag string) (Set, error)
}

// Poller keeps a Snapshot current by polling Identity. It never drops the
// current snapshot on a failed refresh: partner auth keeps working through an
// Identity outage until the snapshot exceeds its maximum staleness.
type Poller struct {
	fetcher  Fetcher
	snapshot *Snapshot
	interval time.Duration
	logger   *slog.Logger
	now      func() time.Time

	etag        string
	emptyStreak int
}

// NewPoller builds a poller for fetcher. A non-positive interval falls back to
// ten seconds; a nil logger falls back to slog.Default.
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

// Run polls until ctx is cancelled. The first fetch happens immediately so a
// healthy Identity fills the snapshot before the first partner request.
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

// Refresh performs one sync. A failed fetch or a rejected key set leaves the
// snapshot untouched.
func (p *Poller) Refresh(ctx context.Context) {
	set, err := p.fetcher.Fetch(ctx, p.etag)

	switch {
	case errors.Is(err, ErrNotModified):
		// Identity revalidated the current set, so it is current again.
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

// apply swaps the snapshot and remembers the ETag for the next conditional
// request. The ETag is only stored for an accepted set, so a rejected one is
// re-fetched in full on the next poll.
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

// admit decides whether a fetched set may replace the current snapshot. An
// empty set needs to be seen twice in a row while the current snapshot is
// non-empty.
func (p *Poller) admit(entries []Entry) bool {
	if len(entries) > 0 {
		p.emptyStreak = 0
		return true
	}
	if p.snapshot.Len() == 0 {
		// Nothing to protect: an empty set is just the current truth.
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

// observe publishes the snapshot's size and age. The age is refreshed on every
// poll, including failed ones, so an alert on it fires during an Identity
// outage.
func (p *Poller) observe() {
	if !p.snapshot.Synced() {
		return
	}
	keysetEntries.Set(float64(p.snapshot.Len()))
	keysetAgeSeconds.Set(p.snapshot.Age(p.now()).Seconds())
}
