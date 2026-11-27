package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/ratelimit"
)

const adminCookie = "pp_admin_token"

// A cost-12 placeholder keeps unknown usernames on the bcrypt path.
const unknownAdminHash = "$2a$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZabcde"

type adminAuth struct {
	queries *sqlc.Queries
	secret  string
	logins  ratelimit.Login
}

type adminUsernameKey struct{}

func adminJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	format, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if format != "application/json" || decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "Expected one JSON request object")
		return false
	}
	return true
}

func (a *adminAuth) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}

	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !adminJSON(w, r, &input) {
		return
	}
	var username string
	allowed, err := a.logins.Check(ip, func() (bool, error) {
		admin, err := a.queries.GetAdminCredentials(r.Context(), input.Username)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = crypto.VerifyPassword([]byte(unknownAdminHash), input.Password)
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if crypto.VerifyPassword([]byte(admin.PasswordHash), input.Password) != nil {
			return false, nil
		}
		username = admin.Username
		return true, nil
	})
	switch {
	case err != nil:
		publicInternalError(w)
	case !allowed:
		WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many failed login attempts from this IP")
	case username == "":
		WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid username or password")
	default:
		token, err := crypto.SignJWT(username, a.secret)
		if err != nil {
			publicInternalError(w)
			return
		}
		claims, err := crypto.VerifyJWT(token, a.secret)
		if err != nil {
			publicInternalError(w)
			return
		}
		expires := claims.ExpiresAt.Time.UTC()
		setAdminCookie(w, r, token, expires, int(crypto.JWTLifetime/time.Second))
		writeJSON(w, http.StatusOK, struct {
			Token     string    `json:"token"`
			ExpiresAt time.Time `json:"expires_at"`
			Username  string    `json:"username"`
		}{token, expires, username})
	}
}

func setAdminCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: adminCookie, Value: token, Path: "/api/admin", Expires: expires, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil,
	})
}

func (a *adminAuth) logout(w http.ResponseWriter, r *http.Request) {
	setAdminCookie(w, r, "", time.Unix(0, 0).UTC(), -1)
	w.WriteHeader(http.StatusNoContent)
}

func (a *adminAuth) require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var token string
		if header := r.Header.Get("Authorization"); header != "" {
			fields := strings.Fields(header)
			if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
				token = fields[1]
			}
		} else if cookie, err := r.Cookie(adminCookie); err == nil {
			token = cookie.Value
		}
		claims, err := crypto.VerifyJWT(token, a.secret)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Admin authentication required")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminUsernameKey{}, claims.Subject)))
	})
}
