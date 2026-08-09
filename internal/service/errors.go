package service

import "fmt"

// PublicError is safe to return to HTTP clients.
type PublicError struct {
	Status  int
	Message string
	Detail  string
}

func (e *PublicError) Error() string {
	if e == nil {
		return "public error"
	}
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s", e.Message, e.Detail)
	}
	return e.Message
}

func newPublicError(status int, message string) *PublicError {
	return &PublicError{Status: status, Message: message}
}
