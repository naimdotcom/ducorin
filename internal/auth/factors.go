package auth

import (
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// LoginFactors says what a device must give to log in.
type LoginFactors string

const (
	// LoginBoth needs the password and an authenticator code: a leaked password alone is not enough.
	LoginBoth LoginFactors = "both"
	// LoginEither lets the password or a code log in on its own.
	LoginEither LoginFactors = "either"
)

const settingLoginFactors = "login_factors"

// loginFactors is LoginBoth unless the user chose LoginEither; anything unknown falls back to the safer one.
func (auth *Auth) loginFactors() LoginFactors {
	value, _, err := auth.store.Setting(settingLoginFactors)
	if err != nil {
		log.Printf("read login factors: %v", err)
	}
	if LoginFactors(value) == LoginEither {
		return LoginEither
	}
	return LoginBoth
}

// loginMethod names what was used, for the device list in Security settings.
func loginMethod(password, code string) string {
	switch {
	case password != "" && code != "":
		return "password+totp"
	case password != "":
		return "password"
	default:
		return "totp"
	}
}

// lockedOut writes the error itself while too many failed attempts block every device. The caller holds loginMutex.
func (auth *Auth) lockedOut(writer http.ResponseWriter) bool {
	now := auth.now()
	if !now.Before(auth.lockedUntil) {
		return false
	}
	retryAfterSeconds := int(math.Ceil(auth.lockedUntil.Sub(now).Seconds()))
	writer.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	minutes := int(math.Ceil(auth.lockedUntil.Sub(now).Minutes()))
	wait := "1 minute"
	if minutes > 1 {
		wait = strconv.Itoa(minutes) + " minutes"
	}
	writeError(writer, http.StatusTooManyRequests, "Too many wrong tries. Try again in "+wait+".")
	return true
}

// verifyLogin checks the factors the current setting needs, writing the error response itself when
// they fail. A failed attempt counts once against the lockout whichever factor was wrong, and the
// message does not say which. The caller holds loginMutex.
func (auth *Auth) verifyLogin(writer http.ResponseWriter, request *http.Request, password, code string) bool {
	if auth.loginFactors() == LoginBoth {
		return auth.verifyBoth(writer, request, password, code)
	}
	if password != "" {
		return auth.verifySecret(writer, request, "password", password)
	}
	if code != "" {
		return auth.verifySecret(writer, request, "totp", code)
	}
	writeError(writer, http.StatusBadRequest, "Enter your password or a code from your authenticator app")
	return false
}

// verifyBoth needs the password and a code; the caller holds loginMutex.
func (auth *Auth) verifyBoth(writer http.ResponseWriter, request *http.Request, password, code string) bool {
	if auth.lockedOut(writer) {
		return false
	}
	code = strings.ReplaceAll(code, " ", "")
	if password == "" || code == "" {
		writeError(writer, http.StatusBadRequest, "Enter your password and a code from your authenticator app")
		return false
	}
	// The password goes first: a wrong password must not use up the code.
	if !auth.checkPassword(password) || !auth.useTOTPCode(code) {
		auth.recordFailedLogin(request)
		writeError(writer, http.StatusUnauthorized, "Wrong password or code")
		return false
	}
	auth.failedLogins = 0
	return true
}

type loginFactorsRequest struct {
	Factors  LoginFactors `json:"factors"`
	Password string       `json:"password"`
	Code     string       `json:"code"`
}

// handleSetLoginFactors changes the login rule. On the Mac it needs nothing more; another device must
// give the password and a code, so a stolen session cannot weaken the login. Sessions stay signed in.
func (auth *Auth) handleSetLoginFactors(writer http.ResponseWriter, request *http.Request) {
	var body loginFactorsRequest
	if !readJSON(writer, request, &body) {
		return
	}
	if body.Factors != LoginBoth && body.Factors != LoginEither {
		writeError(writer, http.StatusBadRequest, "factors must be both or either")
		return
	}
	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if !IsDirectLocal(request) && !auth.verifyBoth(writer, request, body.Password, body.Code) {
		return
	}
	if err := auth.store.SetSettings(map[string]string{settingLoginFactors: string(body.Factors)}); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("login now needs %s factor(s), changed from %s", body.Factors, clientIP(request))
	writeJSON(writer, http.StatusOK, map[string]LoginFactors{"factors": body.Factors})
}
