package errs

import "errors"

var (
	ErrNotFound     = errors.New("resource not found")
	ErrConflict     = errors.New("resource already exists")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrBadInput     = errors.New("invalid input")
)

type AppError struct {
	Kind    error
	Message string
	Err     error
}

func (e *AppError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Kind.Error()
}

func (e *AppError) Unwrap() error {
	return e.Kind
}

func New(kind error, message string) error {
	return &AppError{Kind: kind, Message: message}
}

func Wrap(kind error, message string, err error) error {
	return &AppError{Kind: kind, Message: message, Err: err}
}
