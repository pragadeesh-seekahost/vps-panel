package auth

import (
	"fmt"
	"time"
)

// Message is an error whose text is written for the panel user and shown
// as-is (hence the capitals and full stops).
type Message string

func (m Message) Error() string { return string(m) }

const (
	ErrInvalidCredentials      Message = "The email or password is incorrect."
	ErrInvalidCode             Message = "That code is not valid. Check your authenticator app and try again."
	ErrInvalidClaimToken       Message = "That claim code is not valid or has expired."
	ErrAlreadyClaimed          Message = "This server has already been claimed."
	ErrNotClaimed              Message = "This server has not been claimed yet."
	ErrTicketExpired           Message = "This setup step has expired. Start again with your claim code."
	ErrChallengeExpired        Message = "Your sign-in has expired. Enter your email and password again."
	ErrSessionInvalid          Message = "Your session has ended. Please sign in again."
	ErrInvalidEmail            Message = "Enter a valid email address."
	ErrNotFound                Message = "Not found."
	ErrTOTPAlreadyEnabled      Message = "Two-step login is already set up."
	ErrWrongPassword           Message = "Your current password is incorrect."
	ErrBadRecoveryCode         Message = "That recovery code is not valid or was already used."
	ErrInvalidRootPassword     Message = "That root password is not correct."
	ErrRootPasswordUnavailable Message = "Claiming with the root password is not available on this server. Use the claim code instead."
)

// ErrRateLimited is returned when too many attempts were made.
type ErrRateLimited struct{ RetryAfter time.Duration }

func (e *ErrRateLimited) Error() string {
	return fmt.Sprintf("Too many attempts. Try again in %s.", humanDuration(e.RetryAfter))
}

func humanDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		s := int(d.Seconds()) + 1
		if s == 1 {
			return "1 second"
		}
		return fmt.Sprintf("%d seconds", s)
	default:
		m := int(d.Minutes()) + 1
		if m == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", m)
	}
}
