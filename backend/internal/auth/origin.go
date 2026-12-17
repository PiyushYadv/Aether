package auth

import (
	"net/http"

	"aether/internal/platform/httpx"
)

// CheckOrigin is the CSRF defence for cookie-authenticated mutations, layered on top of
// SameSite=Lax cookies and the application/json requirement in httpx.Decode.
//
// Browsers attach Origin to every cross-origin POST/PUT/PATCH/DELETE and Sec-Fetch-Site
// to every request, so a forged request from another site is always identifiable.
// Requests with neither header come from non-browser clients (curl, CI), which cannot
// ride on a victim's cookies, so they are allowed through to normal authentication.
func CheckOrigin(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && o != allowedOrigin {
				httpx.WriteError(w, r, httpx.Forbidden("Cross-origin request rejected."))
				return
			}
			if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
				httpx.WriteError(w, r, httpx.Forbidden("Cross-site request rejected."))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
