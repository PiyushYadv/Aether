package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const maxBodyBytes = 1 << 20 // 1 MiB

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// Decode reads a JSON body into dst. It insists on Content-Type: application/json
// (an HTML form cannot send that cross-site without a CORS preflight), caps the body
// size, and rejects unknown fields so typos in clients surface as errors.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		return &Error{http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json.", nil}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &maxErr):
			return &Error{http.StatusRequestEntityTooLarge, "body_too_large", "Request body is larger than 1 MiB.", nil}
		case errors.Is(err, io.EOF):
			return BadRequest("Request body is empty.")
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			return BadRequest("Request body is not valid JSON.")
		case errors.As(err, &typeErr):
			return Validation(map[string]string{typeErr.Field: "has the wrong type"})
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			return BadRequest("Unknown field " + strings.TrimPrefix(err.Error(), "json: unknown field ") + ".")
		default:
			return BadRequest("Request body could not be read.")
		}
	}
	if dec.More() {
		return BadRequest("Request body must contain a single JSON object.")
	}
	return nil
}
