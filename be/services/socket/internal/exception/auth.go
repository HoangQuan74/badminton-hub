package exception

import "errors"

var (
	ErrInvalidAccessToken = errors.New("invalid access token")
)
