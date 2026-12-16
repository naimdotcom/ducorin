package auth

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type sessionView struct {
	ID         int64     `json:"id"`
	Device     string    `json:"device"`
	IP         string    `json:"ip"`
	Method     string    `json:"method"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Current    bool      `json:"current"`
}

func (auth *Auth) handleListSessions(writer http.ResponseWriter, request *http.Request) {
	current, _ := auth.currentSession(request)
	sessions, err := auth.store.ActiveLoginSessions(auth.now().Add(-sessionIdleLimit))
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	views := make([]sessionView, 0, len(sessions))
	for _, session := range sessions {
		views = append(views, sessionView{
			ID:         session.ID,
			Device:     describeDevice(session.UserAgent),
			IP:         session.IP,
			Method:     session.Method,
			CreatedAt:  session.CreatedAt,
			LastSeenAt: session.LastSeenAt,
			Current:    session.ID == current.ID,
		})
	}
	writeJSON(writer, http.StatusOK, views)
}

func (auth *Auth) handleRevokeSession(writer http.ResponseWriter, request *http.Request) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid session id")
		return
	}
	if err := auth.store.RevokeLoginSession(id, auth.now()); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	if current, ok := auth.currentSession(request); !ok || current.ID == id {
		clearSessionCookie(writer)
	}
	log.Printf("signed out session %d", id)
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleRevokeOtherSessions signs out every device except the one asking (from the Mac: every device).
func (auth *Auth) handleRevokeOtherSessions(writer http.ResponseWriter, request *http.Request) {
	current, _ := auth.currentSession(request)
	if err := auth.store.RevokeOtherLoginSessions(current.ID, auth.now()); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("signed out all other sessions")
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

type changePasswordRequest struct {
	Method      string `json:"method"`
	Secret      string `json:"secret"`
	NewPassword string `json:"newPassword"`
}

// handleChangePassword needs the current password or an authenticator code from other devices.
// On the Mac it needs neither: that is the recovery path for a forgotten password.
// Every other device is signed out afterwards, in case the old password leaked.
func (auth *Auth) handleChangePassword(writer http.ResponseWriter, request *http.Request) {
	var body changePasswordRequest
	if !readJSON(writer, request, &body) {
		return
	}
	if !auth.SetupComplete() {
		writeError(writer, http.StatusConflict, "Finish setup first")
		return
	}
	if utf8.RuneCountInString(body.NewPassword) < minimumPasswordLength {
		writeError(writer, http.StatusBadRequest, "Password must be at least "+strconv.Itoa(minimumPasswordLength)+" characters")
		return
	}

	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if !IsLocal(request) && !auth.verifySecret(writer, request, body.Method, body.Secret) {
		return
	}
	passwordHash, err := hashPassword(body.NewPassword)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	if err := auth.store.SetSettings(map[string]string{settingPasswordHash: passwordHash}); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := auth.currentSession(request)
	if err := auth.store.RevokeOtherLoginSessions(current.ID, auth.now()); err != nil {
		log.Printf("sign out after password change: %v", err)
	}
	log.Printf("password changed; other sessions signed out")
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

type resetTOTPRequest struct {
	Code string `json:"code"`
}

// handleResetTOTP switches to the pending authenticator key once a code from it is confirmed. Mac only.
func (auth *Auth) handleResetTOTP(writer http.ResponseWriter, request *http.Request) {
	var body resetTOTPRequest
	if !readJSON(writer, request, &body) {
		return
	}
	if !auth.SetupComplete() {
		writeError(writer, http.StatusConflict, "Finish setup first")
		return
	}

	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if auth.pendingTOTPKey == "" {
		writeError(writer, http.StatusBadRequest, "Load the new authenticator QR code first")
		return
	}
	step, ok := matchTOTPStep(auth.pendingTOTPKey, strings.ReplaceAll(body.Code, " ", ""), auth.now())
	if !ok {
		writeError(writer, http.StatusBadRequest, "That code doesn't match. Check the authenticator app and try again.")
		return
	}
	err := auth.store.SetSettings(map[string]string{
		settingTOTPSecret:   auth.pendingTOTPKey,
		settingTOTPLastStep: strconv.FormatInt(step, 10),
	})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	auth.pendingTOTPKey = ""
	auth.pendingTOTPImage = nil
	log.Printf("authenticator reset")
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// describeDevice turns a browser's user agent into a short label like "Chrome on Android".
func describeDevice(userAgent string) string {
	contains := func(part string) bool { return strings.Contains(userAgent, part) }

	system := ""
	switch {
	case contains("Android"):
		system = "Android"
	case contains("iPhone"):
		system = "iPhone"
	case contains("iPad"):
		system = "iPad"
	case contains("Windows"):
		system = "Windows"
	case contains("Mac OS X"), contains("Macintosh"):
		system = "Mac"
	case contains("Linux"):
		system = "Linux"
	}

	browser := ""
	switch {
	case contains("Edg/"), contains("EdgA/"), contains("EdgiOS/"):
		browser = "Edge"
	case contains("OPR/"):
		browser = "Opera"
	case contains("SamsungBrowser/"):
		browser = "Samsung Internet"
	case contains("Firefox/"), contains("FxiOS/"):
		browser = "Firefox"
	case contains("Chrome/"), contains("CriOS/"):
		browser = "Chrome"
	case contains("Safari/"):
		browser = "Safari"
	}

	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return system
	default:
		return "Unknown device"
	}
}
