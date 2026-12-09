package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

type Server struct {
	webauthn *webauthn.WebAuthn
	store    *Store
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// A stand-in for a real sign-in, plus session endpoints.
	mux.HandleFunc("POST /api/signin", s.signIn)
	mux.HandleFunc("GET /api/me", s.requireSession(s.me))
	mux.HandleFunc("POST /api/signout", s.requireSession(s.signOut))

	// Step 1 (old device, signed in): create a restore key.
	mux.HandleFunc("POST /api/restore-key/registration/options", s.requireSession(s.registrationOptions))
	mux.HandleFunc("POST /api/restore-key/registration/verify", s.requireSession(s.registrationVerify))

	// Step 2 (new device, not signed in yet): sign in with the restore key.
	mux.HandleFunc("POST /api/restore-key/authentication/options", s.authenticationOptions)
	mux.HandleFunc("POST /api/restore-key/authentication/verify", s.authenticationVerify)

	return mux
}

type sessionResponse struct {
	Token        string `json:"token"`
	Username     string `json:"username"`
	CredentialID string `json:"credentialId,omitempty"` // the restore key used, if any
}

// signIn signs in with just a user name. Demo only: use a real sign-in in production.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Username) == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	u := s.store.GetOrCreateUser(strings.TrimSpace(req.Username))
	writeJSON(w, sessionResponse{Token: s.store.NewSession(u), Username: u.Name})
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, u *User, _ string) {
	writeJSON(w, map[string]string{"username": u.Name})
}

// signOut ends the session and deactivates the device's restore key, if given.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request, u *User, token string) {
	var req struct {
		RestoreCredentialID string `json:"restoreCredentialId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // the body is optional
	if id, err := base64.RawURLEncoding.DecodeString(req.RestoreCredentialID); err == nil && len(id) > 0 {
		s.store.DeleteRestoreKey(u, id)
	}
	s.store.DeleteSession(token)
	w.WriteHeader(http.StatusNoContent)
}

// registrationOptions returns the requestJson for CreateRestoreCredentialRequest.
func (s *Server) registrationOptions(w http.ResponseWriter, _ *http.Request, u *User, _ string) {
	creation, session, err := s.webauthn.BeginRegistration(u,
		// Restore keys must be discoverable credentials. These are the values the Android docs use.
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// A restore key is created silently, so do not insist on the UV flag in the response.
	session.UserVerification = protocol.VerificationPreferred

	s.store.PutRegistration(u, *session)
	// Credential Manager wants the bare options, without the {"publicKey": ...} wrapper.
	writeJSON(w, creation.Response)
}

// registrationVerify takes CreateRestoreCredentialResponse.responseJson and saves the restore key.
func (s *Server) registrationVerify(w http.ResponseWriter, r *http.Request, u *User, _ string) {
	response, err := protocol.ParseCredentialCreationResponseBody(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid registration response: "+errorDetail(err))
		return
	}
	session, ok := s.store.TakeRegistration(u)
	if !ok {
		writeError(w, http.StatusBadRequest, "no pending registration")
		return
	}
	credential, err := s.webauthn.CreateCredential(u, session, response)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("registration failed (origin %q): %s",
			response.Response.CollectedClientData.Origin, errorDetail(err)))
		return
	}
	s.store.AddRestoreKey(u, *credential)

	id := base64.RawURLEncoding.EncodeToString(credential.ID)
	log.Printf("%s: created restore key %s", u.Name, id)
	writeJSON(w, map[string]string{"credentialId": id})
}

// authenticationOptions returns the requestJson for GetRestoreCredentialOption.
// No session is needed: the app calls it on a new device before anyone has signed in.
func (s *Server) authenticationOptions(w http.ResponseWriter, _ *http.Request) {
	// allowCredentials stays empty: the server does not know the user yet.
	// Restore keys never verify the user, so ask for "discouraged".
	assertion, session, err := s.webauthn.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationDiscouraged),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.PutAuthentication(*session)
	writeJSON(w, assertion.Response)
}

// authenticationVerify takes RestoreCredential.authenticationResponseJson and,
// if it is valid, signs the user in on the new device.
func (s *Server) authenticationVerify(w http.ResponseWriter, r *http.Request) {
	response, err := protocol.ParseCredentialRequestResponseBody(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid authentication response: "+errorDetail(err))
		return
	}
	session, ok := s.store.TakeAuthentication(response.Response.CollectedClientData.Challenge)
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown or already used challenge")
		return
	}

	// The user handle in the response tells us whose restore key this is.
	findUser := func(_, userHandle []byte) (webauthn.User, error) {
		if u := s.store.UserByID(userHandle); u != nil {
			return u, nil
		}
		return nil, fmt.Errorf("unknown user")
	}
	user, credential, err := s.webauthn.ValidatePasskeyLogin(findUser, session, response)
	if err != nil {
		// Also the case for a restore key deactivated by sign-out.
		writeError(w, http.StatusUnauthorized, fmt.Sprintf("authentication failed (origin %q): %s",
			response.Response.CollectedClientData.Origin, errorDetail(err)))
		return
	}

	u := user.(*User)
	id := base64.RawURLEncoding.EncodeToString(credential.ID)
	log.Printf("%s: signed in with restore key %s", u.Name, id)
	writeJSON(w, sessionResponse{Token: s.store.NewSession(u), Username: u.Name, CredentialID: id})
}

// requireSession passes the signed-in user to h, or answers 401.
func (s *Server) requireSession(h func(http.ResponseWriter, *http.Request, *User, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		u := s.store.UserBySession(token)
		if u == nil {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		h(w, r, u, token)
	}
}

// errorDetail includes go-webauthn's debug info, which explains most failures.
func errorDetail(err error) string {
	if e, ok := err.(*protocol.Error); ok && e.DevInfo != "" {
		return e.Details + ": " + e.DevInfo
	}
	return err.Error()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	log.Printf("error: %s", message)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
