package authz

import (
	"errors"
	"fmt"
)

var ErrUnauthorized = errors.New("unauthorized")
var ErrTokenRevoked = fmt.Errorf("%w: token revoked", ErrUnauthorized)
var ErrForbidden = errors.New("forbidden")

type CheckResult struct {
	Allowed     bool
	Reason      string
	UserID      int
	User        string
	Email       string
	AuthVersion int64
	Scope       map[string]string
}
