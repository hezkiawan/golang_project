package user

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeResetStore struct {
	mu           sync.Mutex
	usersByEmail map[string]User
	savedTokens  []string
	lookupGate   chan struct{} // optional: blocks GetUserByEmail until closed
}

func (s *fakeResetStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	if s.lookupGate != nil {
		select {
		case <-s.lookupGate:
		case <-ctx.Done():
			return User{}, ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.usersByEmail[email]
	if !ok {
		return User{}, ErrUserNotFound
	}
	return u, nil
}

func (s *fakeResetStore) CreatePasswordResetToken(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.savedTokens = append(s.savedTokens, tokenHash)
	return nil
}

type sentEmail struct {
	to      string
	subject string
	html    string
}

type fakeMailer struct {
	mu           sync.Mutex
	failAttempts int
	attempts     int
	sent         []sentEmail
}

func (m *fakeMailer) Send(ctx context.Context, to, subject, htmlBody string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts++
	if m.attempts <= m.failAttempts {
		return errors.New("temporary provider outage")
	}
	m.sent = append(m.sent, sentEmail{to: to, subject: subject, html: htmlBody})
	return nil
}

func TestResetDispatcher_ExistingUserSendsEmail(t *testing.T) {
	store := &fakeResetStore{
		usersByEmail: map[string]User{
			"alice@example.com": {ID: 7, Username: "alice", Email: "alice@example.com"},
		},
	}
	mailer := &fakeMailer{}

	d := NewResetDispatcher(2, 10, store, mailer, "http://localhost:3000/")
	if ok := d.Enqueue("alice@example.com"); !ok {
		t.Fatal("expected Enqueue to succeed")
	}
	d.Shutdown()

	if len(store.savedTokens) != 1 {
		t.Fatalf("expected 1 saved reset token, got %d", len(store.savedTokens))
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(mailer.sent))
	}
	got := mailer.sent[0]
	if got.to != "alice@example.com" {
		t.Errorf("expected recipient alice@example.com, got %q", got.to)
	}
	if !strings.Contains(got.html, "http://localhost:3000/reset-password?token=") {
		t.Errorf("expected reset link in HTML body, got: %s", got.html)
	}
}

func TestResetDispatcher_UnknownUserDoesNothing(t *testing.T) {
	store := &fakeResetStore{usersByEmail: map[string]User{}}
	mailer := &fakeMailer{}

	d := NewResetDispatcher(2, 10, store, mailer, "http://localhost:3000")
	if ok := d.Enqueue("nobody@example.com"); !ok {
		t.Fatal("expected Enqueue to succeed")
	}
	d.Shutdown()

	if len(store.savedTokens) != 0 {
		t.Fatalf("expected 0 saved tokens for unknown user, got %d", len(store.savedTokens))
	}
	if len(mailer.sent) != 0 {
		t.Fatalf("expected 0 emails sent for unknown user, got %d", len(mailer.sent))
	}
}

func TestResetDispatcher_RetriesOnceOnTransientError(t *testing.T) {
	store := &fakeResetStore{
		usersByEmail: map[string]User{
			"bob@example.com": {ID: 9, Username: "bob", Email: "bob@example.com"},
		},
	}
	mailer := &fakeMailer{failAttempts: 1}

	d := NewResetDispatcher(1, 5, store, mailer, "http://localhost:3000")
	d.Enqueue("bob@example.com")
	d.Shutdown()

	if mailer.attempts != 2 {
		t.Fatalf("expected 2 send attempts (1 failure + 1 retry), got %d", mailer.attempts)
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("expected 1 delivered email after retry, got %d", len(mailer.sent))
	}
}

func TestResetDispatcher_FullQueueDoesNotBlockAndShutdownDrains(t *testing.T) {
	gate := make(chan struct{})
	store := &fakeResetStore{
		lookupGate: gate,
		usersByEmail: map[string]User{
			"a@example.com": {ID: 1, Username: "a", Email: "a@example.com"},
			"b@example.com": {ID: 2, Username: "b", Email: "b@example.com"},
		},
	}
	mailer := &fakeMailer{}

	// 1 worker + 1 buffered slot => at most 2 jobs accepted while worker is blocked.
	d := NewResetDispatcher(1, 1, store, mailer, "http://localhost:3000")

	if !d.Enqueue("a@example.com") {
		t.Fatal("expected first job to enqueue")
	}
	// Give the single worker a brief moment to pull job 1 out of the channel onto the gate.
	time.Sleep(25 * time.Millisecond)

	if !d.Enqueue("b@example.com") {
		t.Fatal("expected second job to fill the 1-slot buffer")
	}
	if d.Enqueue("overflow@example.com") {
		t.Fatal("expected third job to return false immediately when buffer is full")
	}

	// Unblock worker and verify Shutdown waits until both queued jobs finish.
	close(gate)
	d.Shutdown()
	// Calling Shutdown a second time must be safe (sync.Once).
	d.Shutdown()

	if len(mailer.sent) != 2 {
		t.Fatalf("expected both accepted jobs to finish before Shutdown returned, got %d", len(mailer.sent))
	}
}
