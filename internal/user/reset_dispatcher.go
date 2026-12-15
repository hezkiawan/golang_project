package user

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"
)

const (
	resetJobTimeout = 15 * time.Second
	resetRetryDelay = 500 * time.Millisecond
)

type ResetStore interface {
	GetUserByEmail(ctx context.Context, email string) (User, error)
	CreatePasswordResetToken(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error
}

type ResetDispatcher struct {
	jobs       chan string
	store      ResetStore
	mailer     Mailer
	appBaseURL string
	wg         sync.WaitGroup
	closeOnce  sync.Once
}

func NewResetDispatcher(workers, queueSize int, store ResetStore, mailer Mailer, appBaseURL string) *ResetDispatcher {
	if workers <= 0 {
		workers = 4
	}
	if queueSize <= 0 {
		queueSize = 100
	}

	d := &ResetDispatcher{
		jobs:       make(chan string, queueSize),
		store:      store,
		mailer:     mailer,
		appBaseURL: appBaseURL,
	}

	// create the go routine workers
	// for each worker ;  loop `for email := range d.jobs { d.process(email) }`
	for i := 0; i < workers; i++ {
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			for email := range d.jobs {
				d.process(email)
			}
		}()
	}

	return d
}

func (d *ResetDispatcher) Enqueue(email string) bool {
	// if full returns false -> meaning that email wont be processed
	select {
	case d.jobs <- email:
		return true
	default:
		return false
	}
}

func (d *ResetDispatcher) Shutdown() {
	// closeOnce allows us to make sure this is only called once
	// after closing the channel -> wont take anymore jobs
	d.closeOnce.Do(
		func() {
			// then we wait first
			close(d.jobs)
		})
	// then we wait for current workers to finish
	d.wg.Wait()
}

func (d *ResetDispatcher) process(email string) {
	// the HTTP request already finished so we need to create new Context
	ctx, cancel := context.WithTimeout(context.Background(), resetJobTimeout)
	defer cancel()

	// 4 steps to process an email
	// 1. look up user
	u, err := d.store.GetUserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return
	}
	if err != nil {
		log.Println("reset worker lookup:", err)
		return
	}

	//2. generate reset token
	rawToken, tokenHash, err := GenerateResetToken()
	if err != nil {
		log.Println("reset worker token generation:", err)
		return
	}

	// 3. save reset token to db
	err = d.store.CreatePasswordResetToken(ctx, u.ID, tokenHash, time.Now().Add(resetTokenTTL))
	if err != nil {
		log.Println("reset worker create token::", err)
		return
	}

	// 4. create resetURL and render html
	resetURL := strings.TrimRight(d.appBaseURL, "/") + "/reset-password?token=" + rawToken
	html, err := RenderPasswordResetEmail(u.Username, resetURL, resetTokenTTL)
	if err != nil {
		log.Println("reset worker render html:", err)
		return
	}

	// Send the email
	err = d.mailer.Send(ctx, u.Email, "Reset your HomeFix Password", html)
	if err == nil {
		return
	}
	// log first attempt
	log.Println("reset worker send attempt 1 failed:", err)

	// we create a timer, when this timer is done it will send current time to its channel
	timer := time.NewTimer(resetRetryDelay)
	defer timer.Stop()

	// we choose between timer is done or ctx is done
	select {
	case <-timer.C:
		// if timer rings first, try sending one more time
		err = d.mailer.Send(ctx, u.Email, "Reset your HomeFix Password", html)
		if err == nil {
			return
		}
		log.Println("reset worker send last attempt failed:", err)
	case <-ctx.Done():
		return
	}
}
