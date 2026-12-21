package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"ducorin/internal/store"
)

const (
	// settingPasskeyUser is the random user handle passkeys are registered under; Ducorin has one user.
	settingPasskeyUser    = "passkey_user_id"
	ceremonyCookieName    = "ducorin_passkey"
	ceremonyLifetime      = 5 * time.Minute
	maxPasskeyNameRunes   = 60
	passkeyOnlyOverHTTPS  = "Passkeys only work on your phone's https address from the Connect page."
	passkeySignInFailed   = "That passkey didn't work. Sign in with your password and code instead."
	passkeyAddFailed      = "The passkey wasn't added. Try again, or check that your phone has a screen lock."
	passkeyMethod         = "passkey"
	passkeyDefaultName    = "Passkey"
	passkeyCeremonyFailed = "This passkey request expired. Try again."
)

// ceremonies holds the challenge of each passkey request between its begin and finish calls.
type ceremonies struct {
	mutex   sync.Mutex
	pending map[string]ceremony
}

type ceremony struct {
	data    webauthn.SessionData
	name    string
	expires time.Time
}

func (list *ceremonies) start(writer http.ResponseWriter, data *webauthn.SessionData, name string, now time.Time) {
	idBytes := make([]byte, 16)
	rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)
	list.mutex.Lock()
	if list.pending == nil {
		list.pending = map[string]ceremony{}
	}
	for key, each := range list.pending {
		if now.After(each.expires) {
			delete(list.pending, key)
		}
	}
	list.pending[id] = ceremony{data: *data, name: name, expires: now.Add(ceremonyLifetime)}
	list.mutex.Unlock()
	http.SetCookie(writer, &http.Cookie{Name: ceremonyCookieName, Value: id, Path: "/api/auth/passkeys", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: int(ceremonyLifetime.Seconds())})
}

// finish takes the request's ceremony out, so each challenge is answered at most once.
func (list *ceremonies) finish(request *http.Request, now time.Time) (ceremony, bool) {
	cookie, err := request.Cookie(ceremonyCookieName)
	if err != nil {
		return ceremony{}, false
	}
	list.mutex.Lock()
	defer list.mutex.Unlock()
	found, ok := list.pending[cookie.Value]
	delete(list.pending, cookie.Value)
	return found, ok && now.Before(found.expires)
}

// passkeyUser is Ducorin's single user as the WebAuthn library sees it.
type passkeyUser struct {
	id          []byte
	credentials []webauthn.Credential
}

func (user passkeyUser) WebAuthnID() []byte                         { return user.id }
func (user passkeyUser) WebAuthnName() string                       { return "Ducorin" }
func (user passkeyUser) WebAuthnDisplayName() string                { return "Ducorin" }
func (user passkeyUser) WebAuthnCredentials() []webauthn.Credential { return user.credentials }

func (auth *Auth) passkeyUser() (passkeyUser, error) {
	id, _, err := auth.store.Setting(settingPasskeyUser)
	if err != nil {
		return passkeyUser{}, err
	}
	if id == "" {
		idBytes := make([]byte, 32)
		if _, err := rand.Read(idBytes); err != nil {
			return passkeyUser{}, err
		}
		id = hex.EncodeToString(idBytes)
		if err := auth.store.SetSettings(map[string]string{settingPasskeyUser: id}); err != nil {
			return passkeyUser{}, err
		}
	}
	decoded, err := hex.DecodeString(id)
	if err != nil {
		return passkeyUser{}, err
	}
	saved, err := auth.store.Passkeys()
	if err != nil {
		return passkeyUser{}, err
	}
	user := passkeyUser{id: decoded}
	for _, passkey := range saved {
		var credential webauthn.Credential
		if json.Unmarshal([]byte(passkey.Credential), &credential) == nil {
			user.credentials = append(user.credentials, credential)
		}
	}
	return user, nil
}

// relyingParty ties passkeys to the Tailscale https name the request came in on. Browsers only allow
// passkeys on https with a real name, so 127.0.0.1 and plain http are refused.
func relyingParty(request *http.Request) (*webauthn.WebAuthn, error) {
	host, _, err := net.SplitHostPort(request.Host)
	if err != nil {
		host = request.Host
	}
	if request.TLS == nil || !strings.HasSuffix(host, ".ts.net") {
		return nil, errors.New(passkeyOnlyOverHTTPS)
	}
	return webauthn.New(&webauthn.Config{
		RPID:          host,
		RPDisplayName: "Ducorin",
		RPOrigins:     []string{"https://" + request.Host},
	})
}

func (auth *Auth) hasPasskeys() bool {
	saved, err := auth.store.Passkeys()
	return err == nil && len(saved) > 0
}

type addPasskeyRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

// handleAddPasskeyBegin needs the password and a code, so a stolen session can't add its own passkey.
func (auth *Auth) handleAddPasskeyBegin(writer http.ResponseWriter, request *http.Request) {
	var body addPasskeyRequest
	if !readJSON(writer, request, &body) {
		return
	}
	party, err := relyingParty(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = passkeyDefaultName
	}
	if utf8.RuneCountInString(name) > maxPasskeyNameRunes {
		writeError(writer, http.StatusBadRequest, "Keep the name under 60 characters")
		return
	}
	auth.loginMutex.Lock()
	ok := auth.verifyBoth(writer, request, body.Password, body.Code)
	auth.loginMutex.Unlock()
	if !ok {
		return
	}
	user, err := auth.passkeyUser()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	creation, data, err := party.BeginRegistration(user,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(webauthn.Credentials(user.credentials).CredentialDescriptors()),
	)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	auth.ceremonies.start(writer, data, name, auth.now())
	writeJSON(writer, http.StatusOK, creation)
}

func (auth *Auth) handleAddPasskeyFinish(writer http.ResponseWriter, request *http.Request) {
	party, err := relyingParty(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	started, ok := auth.ceremonies.finish(request, auth.now())
	if !ok {
		writeError(writer, http.StatusBadRequest, passkeyCeremonyFailed)
		return
	}
	user, err := auth.passkeyUser()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBodyBytes)
	credential, err := party.FinishRegistration(user, started.data, request)
	if err != nil {
		log.Printf("add passkey: %v", err)
		writeError(writer, http.StatusBadRequest, passkeyAddFailed)
		return
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	if err := auth.store.AddPasskey(store.Passkey{
		CredentialID: base64.RawURLEncoding.EncodeToString(credential.ID),
		Credential:   string(encoded),
		Name:         started.name,
		CreatedAt:    auth.now(),
	}); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("passkey %q added from %s", started.name, clientIP(request))
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

func (auth *Auth) handlePasskeyLoginBegin(writer http.ResponseWriter, request *http.Request) {
	party, err := relyingParty(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if !auth.SetupComplete() || !auth.hasPasskeys() {
		writeError(writer, http.StatusBadRequest, "No passkey is set up yet. Sign in with your password and code.")
		return
	}
	auth.loginMutex.Lock()
	locked := auth.lockedOut(writer)
	auth.loginMutex.Unlock()
	if locked {
		return
	}
	assertion, data, err := party.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	auth.ceremonies.start(writer, data, "", auth.now())
	writeJSON(writer, http.StatusOK, assertion)
}

// handlePasskeyLoginFinish signs in with a passkey alone: it is bound to this site, held by the
// device, and unlocked with the face, fingerprint or PIN, so it stands in for the password and code.
func (auth *Auth) handlePasskeyLoginFinish(writer http.ResponseWriter, request *http.Request) {
	party, err := relyingParty(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	started, ok := auth.ceremonies.finish(request, auth.now())
	if !ok {
		writeError(writer, http.StatusBadRequest, passkeyCeremonyFailed)
		return
	}
	auth.loginMutex.Lock()
	defer auth.loginMutex.Unlock()
	if auth.lockedOut(writer) {
		return
	}
	user, err := auth.passkeyUser()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBodyBytes)
	credential, err := party.FinishDiscoverableLogin(func(_, userHandle []byte) (webauthn.User, error) {
		if string(userHandle) != string(user.id) {
			return nil, errors.New("passkey belongs to another user")
		}
		return user, nil
	}, started.data, request)
	if err != nil {
		log.Printf("passkey sign-in: %v", err)
		auth.recordFailedLogin(request)
		writeError(writer, http.StatusUnauthorized, passkeySignInFailed)
		return
	}
	auth.failedLogins = 0
	if encoded, err := json.Marshal(credential); err == nil {
		if err := auth.store.UsePasskey(base64.RawURLEncoding.EncodeToString(credential.ID), string(encoded), auth.now()); err != nil {
			log.Printf("passkey sign-in: %v", err)
		}
	}
	if err := auth.startSession(writer, request, passkeyMethod); err != nil {
		log.Printf("start login session: %v", err)
		writeError(writer, http.StatusInternalServerError, "Couldn't sign you in. Try again.")
		return
	}
	log.Printf("login by passkey from %s", clientIP(request))
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

func (auth *Auth) handleListPasskeys(writer http.ResponseWriter, request *http.Request) {
	saved, err := auth.store.Passkeys()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	_, available := relyingParty(request)
	writeJSON(writer, http.StatusOK, map[string]any{"passkeys": saved, "available": available == nil})
}

func (auth *Auth) handleDeletePasskey(writer http.ResponseWriter, request *http.Request) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil {
		writeError(writer, http.StatusNotFound, "This passkey no longer exists.")
		return
	}
	if err := auth.store.DeletePasskey(id); err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("passkey %d removed from %s", id, clientIP(request))
	writer.WriteHeader(http.StatusNoContent)
}
