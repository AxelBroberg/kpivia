package api

import (
	"errors"
	"net/http"
)

// httpError is returned by handlers for client errors; responseError
// renders it as problem+json with its status and detail. The detail must be
// safe to show to the client.
type httpError struct {
	status int
	detail string
}

func (e *httpError) Error() string { return e.detail }

func clientError(status int, detail string) error { return &httpError{status: status, detail: detail} }

func asHTTPError(err error) (*httpError, bool) {
	var he *httpError
	if errors.As(err, &he) {
		return he, true
	}
	return nil, false
}

var errNotFound = clientError(http.StatusNotFound, "")
