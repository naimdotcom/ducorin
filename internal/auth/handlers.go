package auth

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"
)

const maxRequestBodyBytes = 64 * 1024

func (auth *Auth) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/status", auth.handleStatus)
	mux.HandleFunc("POST /api/auth/login", auth.handleLogin)
	mux.HandleFunc("PUT /api/auth/login-factors", auth.handleSetLoginFactors)
	mux.HandleFunc("GET /api/auth/local", localOnly(auth.handleOneTimeLogin))
	mux.HandleFunc("POST /api/auth/logout", auth.handleLogout)
	mux.HandleFunc("GET /api/totp/pending.png", localOnly(auth.handlePendingTOTPImage))
	mux.HandleFunc("POST /api/setup", localOnly(auth.handleSetup))
	mux.HandleFunc("GET /api/auth/sessions", auth.handleListSessions)
	mux.HandleFunc("DELETE /api/auth/sessions/{id}", auth.handleRevokeSession)
	mux.HandleFunc("POST /api/auth/sessions/revoke-others", auth.handleRevokeOtherSessions)
	mux.HandleFunc("POST /api/auth/password", auth.handleChangePassword)
	mux.HandleFunc("POST /api/auth/totp", localOnly(auth.handleResetTOTP))
	mux.HandleFunc("GET /api/auth/passkeys", auth.handleListPasskeys)
	mux.HandleFunc("DELETE /api/auth/passkeys/{id}", auth.handleDeletePasskey)
	mux.HandleFunc("POST /api/auth/passkeys/add/begin", auth.handleAddPasskeyBegin)
	mux.HandleFunc("POST /api/auth/passkeys/add/finish", auth.handleAddPasskeyFinish)
	mux.HandleFunc("POST /api/auth/passkeys/login/begin", auth.handlePasskeyLoginBegin)
	mux.HandleFunc("POST /api/auth/passkeys/login/finish", auth.handlePasskeyLoginFinish)
}

func localOnly(handler http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !IsDirectLocal(request) {
			writeError(writer, http.StatusForbidden, LocalOnlyMessage)
			return
		}
		handler(writer, request)
	}
}

func (auth *Auth) handleStatus(writer http.ResponseWriter, request *http.Request) {
	local := IsDirectLocal(request)
	setupComplete := auth.SetupComplete()
	authenticated := local && !setupComplete
	if setupComplete {
		_, authenticated = auth.currentSession(request)
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"authenticated": authenticated,
		"local":         local,
		"setupComplete": setupComplete,
		"loginFactors":  auth.loginFactors(),
		"passkeys":      setupComplete && auth.hasPasskeys(),
	})
}

type loginRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
	// Method and Secret are the one-factor body a page from before the login setting still sends.
	Method string `json:"method,omitempty"`
	Secret string `json:"secret,omitempty"`
}

func (auth *Auth) handleLogin(writer http.ResponseWriter, request *http.Request) {
	var body loginRequest
	if !readJSON(writer, request, &body) {
		return
	}
	if !auth.SetupComplete() {
		writeError(writer, http.StatusConflict, "Finish setup on your Mac first")
		return
	}

	switch body.Method {
	case "password":
		body.Password = body.Secret
	case "totp":
		body.Code = body.Secret
	}

	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if !auth.verifyLogin(writer, request, body.Password, body.Code) {
		return
	}
	method := loginMethod(body.Password, body.Code)
	if err := auth.startSession(writer, request, method); err != nil {
		log.Printf("start login session: %v", err)
		writeError(writer, http.StatusInternalServerError, "could not log in")
		return
	}
	log.Printf("login by %s from %s", method, clientIP(request))
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// verifySecret checks a password or authenticator code under the shared lockout, writing the error
// response itself when it fails. Login and password change both use it, so neither can be brute-forced.
// The caller holds loginMutex.
func (auth *Auth) verifySecret(writer http.ResponseWriter, request *http.Request, method, secret string) bool {
	if auth.lockedOut(writer) {
		return false
	}

	var ok bool
	var failureMessage string
	switch method {
	case "password":
		ok = auth.checkPassword(secret)
		failureMessage = "Wrong password"
	case "totp":
		ok = auth.useTOTPCode(strings.ReplaceAll(secret, " ", ""))
		failureMessage = "Wrong or already used code"
	default:
		writeError(writer, http.StatusBadRequest, "unknown method")
		return false
	}
	if !ok {
		auth.recordFailedLogin(request)
		writeError(writer, http.StatusUnauthorized, failureMessage)
		return false
	}
	auth.failedLogins = 0
	return true
}

// recordFailedLogin counts failures across all devices; the caller holds loginMutex.
func (auth *Auth) recordFailedLogin(request *http.Request) {
	now := auth.now()
	if auth.failedLogins == 0 || now.Sub(auth.firstFailureAt) > lockoutDuration {
		auth.failedLogins = 0
		auth.firstFailureAt = now
	}
	auth.failedLogins++
	log.Printf("failed login %d/%d from %s", auth.failedLogins, maxFailedLogins, clientIP(request))
	if auth.failedLogins >= maxFailedLogins {
		auth.lockedUntil = now.Add(lockoutDuration)
		auth.failedLogins = 0
		log.Printf("login locked for %s", lockoutDuration)
	}
}

func (auth *Auth) checkPassword(password string) bool {
	hash, ok, err := auth.store.Setting(settingPasswordHash)
	if err != nil || !ok {
		return false
	}
	return verifyPassword(password, hash)
}

// useTOTPCode accepts each code once: its time step must be newer than the last accepted one.
// The caller holds loginMutex.
func (auth *Auth) useTOTPCode(code string) bool {
	secret := auth.currentTOTPSecret()
	if secret == "" {
		return false
	}
	step, matched := matchTOTPStep(secret, code, auth.now())
	if !matched {
		return false
	}
	lastStepText, _, _ := auth.store.Setting(settingTOTPLastStep)
	lastStep, _ := strconv.ParseInt(lastStepText, 10, 64)
	if step <= lastStep {
		return false
	}
	if err := auth.store.SetSettings(map[string]string{settingTOTPLastStep: strconv.FormatInt(step, 10)}); err != nil {
		log.Printf("save authenticator step: %v", err)
		return false
	}
	return true
}

func (auth *Auth) handleLogout(writer http.ResponseWriter, request *http.Request) {
	if session, ok := auth.currentSession(request); ok {
		if err := auth.store.RevokeLoginSession(session.ID, auth.now()); err != nil {
			log.Printf("revoke login session: %v", err)
		}
	}
	clearSessionCookie(writer)
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handlePendingTOTPImage shows the QR code of a new authenticator key, used by first-run setup and by reset.
// The key only takes effect once a code from it is confirmed.
func (auth *Auth) handlePendingTOTPImage(writer http.ResponseWriter, _ *http.Request) {
	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if auth.pendingTOTPKey == "" {
		key, err := newTOTPKey(ComputerName())
		if err != nil {
			writeError(writer, http.StatusInternalServerError, err.Error())
			return
		}
		image, err := qrcode.Encode(key.URL(), qrcode.Medium, 512)
		if err != nil {
			writeError(writer, http.StatusInternalServerError, err.Error())
			return
		}
		auth.pendingTOTPKey = key.Secret()
		auth.pendingTOTPImage = image
	}
	writer.Header().Set("Content-Type", "image/png")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Write(auth.pendingTOTPImage)
}

type setupRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (auth *Auth) handleSetup(writer http.ResponseWriter, request *http.Request) {
	var body setupRequest
	if !readJSON(writer, request, &body) {
		return
	}
	if auth.SetupComplete() {
		writeError(writer, http.StatusConflict, "setup is already complete")
		return
	}
	if utf8.RuneCountInString(body.Password) < minimumPasswordLength {
		writeError(writer, http.StatusBadRequest, "Password must be at least "+strconv.Itoa(minimumPasswordLength)+" characters")
		return
	}

	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if auth.pendingTOTPKey == "" {
		writeError(writer, http.StatusBadRequest, "Load the authenticator QR code first")
		return
	}
	step, ok := matchTOTPStep(auth.pendingTOTPKey, strings.ReplaceAll(body.Code, " ", ""), auth.now())
	if !ok {
		writeError(writer, http.StatusBadRequest, "That code doesn't match. Check the authenticator app and try again.")
		return
	}
	passwordHash, err := hashPassword(body.Password)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	if err := auth.adoptPendingTOTPKey(step, map[string]string{settingPasswordHash: passwordHash}); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	if err := auth.startSession(writer, request, "local"); err != nil {
		log.Printf("start setup session: %v", err)
	}
	log.Printf("setup complete")
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// ComputerName is this computer's network name without ".local", e.g. "Naims-MacBook-Air". It labels the
// authenticator app entry and the computer on the phone.
func ComputerName() string {
	name, err := os.Hostname()
	if err != nil {
		return "this computer"
	}
	return strings.TrimSuffix(name, ".local")
}

func readJSON(writer http.ResponseWriter, request *http.Request, target any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBodyBytes)
	if err := json.NewDecoder(request.Body).Decode(target); err != nil {
		writeError(writer, http.StatusBadRequest, BadRequestMessage)
		return false
	}
	return true
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	json.NewEncoder(writer).Encode(body)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}
