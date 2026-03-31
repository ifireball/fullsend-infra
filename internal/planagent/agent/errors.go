package agent

import "errors"

// OperationalError wraps failures that must not remove the plan label and should yield a non-zero CLI exit.
type OperationalError struct {
	Err error
}

func (e OperationalError) Error() string {
	return e.Err.Error()
}

func (e OperationalError) Unwrap() error {
	return e.Err
}

// IsOperationalError reports whether err wraps OperationalError.
func IsOperationalError(err error) bool {
	return errors.As(err, &OperationalError{})
}
