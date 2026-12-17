package auth

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const oneTimeTokenTTL = time.Minute

type oneTimeToken struct {
	expiresAt time.Time
}

// MintOneTimeToken creates a single-use, short-lived token in memory for opening the UI on this computer.
func (auth *Auth) MintOneTimeToken() (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	token := hex.EncodeToString(tokenBytes)
	now := auth.now()

	auth.oneTimeMutex.Lock()
	defer auth.oneTimeMutex.Unlock()
	if auth.oneTimeTokens == nil {
		auth.oneTimeTokens = map[string]oneTimeToken{}
	}
	for key, entry := range auth.oneTimeTokens {
		if !now.Before(entry.expiresAt) {
			delete(auth.oneTimeTokens, key)
		}
	}
	auth.oneTimeTokens[token] = oneTimeToken{expiresAt: now.Add(oneTimeTokenTTL)}
	return token, nil
}

func (auth *Auth) consumeOneTimeToken(token string) bool {
	if token == "" {
		return false
	}
	now := auth.now()
	auth.oneTimeMutex.Lock()
	defer auth.oneTimeMutex.Unlock()
	entry, ok := auth.oneTimeTokens[token]
	if ok {
		delete(auth.oneTimeTokens, token)
	}
	for key, existing := range auth.oneTimeTokens {
		if !now.Before(existing.expiresAt) {
			delete(auth.oneTimeTokens, key)
		}
	}
	return ok && now.Before(entry.expiresAt)
}

// SafeRedirectPath ensures a redirect target stays on this origin, falling back to "/".
func SafeRedirectPath(raw string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, `/\`) {
		return "/"
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return "/"
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return "/"
	}
	return raw
}

func (auth *Auth) handleOneTimeLogin(writer http.ResponseWriter, request *http.Request) {
	token := request.URL.Query().Get("token")
	if !auth.consumeOneTimeToken(token) {
		writeError(writer, http.StatusUnauthorized, "invalid or expired login link")
		return
	}
	if auth.SetupComplete() {
		if err := auth.startSession(writer, request, "local"); err != nil {
			log.Printf("start one-time login session: %v", err)
			writeError(writer, http.StatusInternalServerError, "could not log in")
			return
		}
	}
	target := SafeRedirectPath(request.URL.Query().Get("next"))
	http.Redirect(writer, request, target, http.StatusSeeOther)
}
