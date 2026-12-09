package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"sync"

	"github.com/go-webauthn/webauthn/webauthn"
)

// User is a demo account. It implements webauthn.User.
//
// A real service should keep restore keys apart from passkeys: restore keys are
// asserted without user verification and must not be accepted as passkeys.
type User struct {
	ID          []byte
	Name        string
	RestoreKeys []webauthn.Credential
}

func (u *User) WebAuthnID() []byte                         { return u.ID }
func (u *User) WebAuthnName() string                       { return u.Name }
func (u *User) WebAuthnDisplayName() string                { return u.Name }
func (u *User) WebAuthnCredentials() []webauthn.Credential { return u.RestoreKeys }

// Store keeps everything in memory. It is lost when the server stops.
type Store struct {
	mu sync.Mutex

	users    map[string]*User // key: user name
	sessions map[string]*User // key: bearer token

	registrations   map[string]webauthn.SessionData // pending registrations; key: user name
	authentications map[string]webauthn.SessionData // pending authentications; key: challenge
}

func NewStore() *Store {
	return &Store{
		users:           map[string]*User{},
		sessions:        map[string]*User{},
		registrations:   map[string]webauthn.SessionData{},
		authentications: map[string]webauthn.SessionData{},
	}
}

// GetOrCreateUser returns the user with the given name, creating it on first use.
func (s *Store) GetOrCreateUser(name string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[name]
	if !ok {
		u = &User{ID: randomBytes(32), Name: name}
		s.users[name] = u
	}
	return u
}

// UserByID finds a user by WebAuthn user handle.
func (s *Store) UserByID(id []byte) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if bytes.Equal(u.ID, id) {
			return u
		}
	}
	return nil
}

func (s *Store) NewSession(u *User) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	token := base64.RawURLEncoding.EncodeToString(randomBytes(32))
	s.sessions[token] = u
	return token
}

func (s *Store) UserBySession(token string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[token]
}

func (s *Store) DeleteSession(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

func (s *Store) PutRegistration(u *User, sd webauthn.SessionData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registrations[u.Name] = sd
}

// TakeRegistration returns and removes the user's pending registration.
func (s *Store) TakeRegistration(u *User) (webauthn.SessionData, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sd, ok := s.registrations[u.Name]
	delete(s.registrations, u.Name)
	return sd, ok
}

func (s *Store) PutAuthentication(sd webauthn.SessionData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authentications[sd.Challenge] = sd
}

// TakeAuthentication returns and removes the pending authentication for the challenge,
// so that each challenge can be used only once.
func (s *Store) TakeAuthentication(challenge string) (webauthn.SessionData, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sd, ok := s.authentications[challenge]
	delete(s.authentications, challenge)
	return sd, ok
}

func (s *Store) AddRestoreKey(u *User, c webauthn.Credential) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u.RestoreKeys = append(u.RestoreKeys, c)
}

// DeleteRestoreKey deactivates a restore key so it can no longer be used to sign in.
func (s *Store) DeleteRestoreKey(u *User, credentialID []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range u.RestoreKeys {
		if bytes.Equal(c.ID, credentialID) {
			u.RestoreKeys = append(u.RestoreKeys[:i], u.RestoreKeys[i+1:]...)
			return
		}
	}
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails, see crypto/rand docs
	return b
}
