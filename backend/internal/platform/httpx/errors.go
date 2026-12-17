// Package httpx holds the HTTP plumbing shared by every module: error responses,
// JSON encoding and decoding, request IDs and client IP resolution.
package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// Error is an error that knows how to present itself to an API client.
// Anything that is not an *Error becomes a generic 500 and is logged, so internal
// details (SQL, stack traces, upstream responses) never reach the client.
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

func BadRequest(msg string) *Error { return &Error{http.StatusBadRequest, "bad_request", msg, nil} }
func Unauthorized(msg string) *Error {
	return &Error{http.StatusUnauthorized, "unauthenticated", msg, nil}
}
func Forbidden(msg string) *Error { return &Error{http.StatusForbidden, "forbidden", msg, nil} }
func NotFound(msg string) *Error  { return &Error{http.StatusNotFound, "not_found", msg, nil} }
func Conflict(msg string) *Error  { return &Error{http.StatusConflict, "conflict", msg, nil} }

// Unprocessable is a well-formed request that asks for something not allowed.
func Unprocessable(msg string) *Error {
	return &Error{http.StatusUnprocessableEntity, "unprocessable", msg, nil}
}

// Upstream reports that a service Aether depends on (GitHub) refused or failed a request.
func Upstream(msg string) *Error { return &Error{http.StatusBadGateway, "upstream_error", msg, nil} }
func Validation(fields map[string]string) *Error {
	return &Error{http.StatusUnprocessableEntity, "validation_failed", "Some fields are invalid.", fields}
}

type errorBody struct {
	Error struct {
		*Error
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		slog.ErrorContext(r.Context(), "unhandled error", "err", err, "method", r.Method, "path", r.URL.Path)
		apiErr = &Error{http.StatusInternalServerError, "internal", "Something went wrong on our side. Quote the request ID if you report it.", nil}
	}
	var body errorBody
	body.Error.Error = apiErr
	body.Error.RequestID = RequestID(r.Context())
	WriteJSON(w, apiErr.Status, body)
}

// HandlerFunc is an http.HandlerFunc that returns an error instead of writing one itself.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func Handle(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}
