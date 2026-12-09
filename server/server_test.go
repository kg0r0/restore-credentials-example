package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fxamacker/cbor/v2"
)

const (
	testRPID   = "example.com"
	testOrigin = "android:apk-key-hash:2jmj7l5rSw0yVb-vlWAYkK-YBwk"
)

var b64 = base64.RawURLEncoding

// fakeRestoreKey plays the part of Credential Manager holding a restore key:
// it signs with UV=0 (silent), UP=1, and marks the key backup-eligible.
type fakeRestoreKey struct {
	priv   *ecdsa.PrivateKey
	id     []byte
	user   []byte
	origin string
}

const (
	flagUP = 0x01
	flagUV = 0x04
	flagBE = 0x08
	flagBS = 0x10
	flagAT = 0x40
)

func (k *fakeRestoreKey) clientData(typ, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": k.origin})
	return b
}

func (k *fakeRestoreKey) create(t *testing.T, options map[string]any) []byte {
	t.Helper()
	k.user, _ = b64.DecodeString(options["user"].(map[string]any)["id"].(string))
	cd := k.clientData("webauthn.create", options["challenge"].(string))

	x, y := k.priv.X.FillBytes(make([]byte, 32)), k.priv.Y.FillBytes(make([]byte, 32))
	coseKey, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: x, -3: y})
	rpHash := sha256.Sum256([]byte(testRPID))
	authData := append([]byte{}, rpHash[:]...)
	authData = append(authData, flagUP|flagBE|flagBS|flagAT)
	authData = binary.BigEndian.AppendUint32(authData, 0)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(k.id)))
	authData = append(authData, k.id...)
	authData = append(authData, coseKey...)
	attObj, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})

	resp, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(cd),
			"attestationObject": b64.EncodeToString(attObj),
		},
	})
	return resp
}

func (k *fakeRestoreKey) get(t *testing.T, options map[string]any) []byte {
	t.Helper()
	cd := k.clientData("webauthn.get", options["challenge"].(string))
	rpHash := sha256.Sum256([]byte(testRPID))
	authData := append([]byte{}, rpHash[:]...)
	authData = append(authData, flagUP|flagBE|flagBS) // no UV: restore keys are silent
	authData = binary.BigEndian.AppendUint32(authData, 0)
	cdHash := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, authData...), cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	resp, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(cd),
			"authenticatorData": b64.EncodeToString(authData),
			"signature":         b64.EncodeToString(sig),
			"userHandle":        b64.EncodeToString(k.user),
		},
	})
	return resp
}

func newFakeKey(t *testing.T, origin string) *fakeRestoreKey {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeRestoreKey{priv: priv, id: randomBytes(16), origin: origin}
}

type client struct {
	t     *testing.T
	base  string
	token string
}

func (c *client) do(method, path string, body []byte, out any) int {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func newTestServer(t *testing.T) *httptest.Server {
	wa, err := newWebAuthn(testRPID, "Test", []string{testOrigin})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer((&Server{webauthn: wa, store: NewStore()}).Routes())
	t.Cleanup(ts.Close)
	return ts
}

// signInAndRegister signs in on the "old device" and creates a restore key.
func signInAndRegister(t *testing.T, ts *httptest.Server, key *fakeRestoreKey) (*client, string) {
	old := &client{t: t, base: ts.URL}
	var sess sessionResponse
	if code := old.do("POST", "/api/signin", []byte(`{"username":"alice"}`), &sess); code != 200 {
		t.Fatalf("signin: %d", code)
	}
	old.token = sess.Token

	var opts map[string]any
	if code := old.do("POST", "/api/restore-key/registration/options", nil, &opts); code != 200 {
		t.Fatalf("registration options: %d", code)
	}
	sel := opts["authenticatorSelection"].(map[string]any)
	if sel["residentKey"] != "required" || sel["requireResidentKey"] != true {
		t.Fatalf("restore keys must be discoverable, got %v", sel)
	}
	var reg map[string]string
	if code := old.do("POST", "/api/restore-key/registration/verify", key.create(t, opts), &reg); code != 200 {
		t.Fatalf("registration verify: %d %v", code, reg)
	}
	return old, reg["credentialId"]
}

func restore(t *testing.T, ts *httptest.Server, key *fakeRestoreKey) (int, sessionResponse) {
	fresh := &client{t: t, base: ts.URL}
	var opts map[string]any
	if code := fresh.do("POST", "/api/restore-key/authentication/options", nil, &opts); code != 200 {
		t.Fatalf("authentication options: %d", code)
	}
	if opts["userVerification"] != "discouraged" {
		t.Fatalf("userVerification = %v, want discouraged", opts["userVerification"])
	}
	var sess sessionResponse
	code := fresh.do("POST", "/api/restore-key/authentication/verify", key.get(t, opts), &sess)
	return code, sess
}

func TestRestoreFlow(t *testing.T) {
	ts := newTestServer(t)
	key := newFakeKey(t, testOrigin)
	_, credID := signInAndRegister(t, ts, key)

	code, sess := restore(t, ts, key)
	if code != 200 || sess.Username != "alice" || sess.CredentialID != credID {
		t.Fatalf("restore: %d %+v", code, sess)
	}

	// The restored session works.
	c := &client{t: t, base: ts.URL, token: sess.Token}
	var me map[string]string
	if code := c.do("GET", "/api/me", nil, &me); code != 200 || me["username"] != "alice" {
		t.Fatalf("me: %d %+v", code, me)
	}
}

func TestSignOutDeactivatesRestoreKey(t *testing.T) {
	ts := newTestServer(t)
	key := newFakeKey(t, testOrigin)
	old, credID := signInAndRegister(t, ts, key)

	body, _ := json.Marshal(map[string]string{"restoreCredentialId": credID})
	if code := old.do("POST", "/api/signout", body, nil); code != 204 {
		t.Fatalf("signout: %d", code)
	}
	if code, _ := restore(t, ts, key); code != http.StatusUnauthorized {
		t.Fatalf("restore after sign-out: %d, want 401", code)
	}
}

func TestUnknownOriginRejected(t *testing.T) {
	ts := newTestServer(t)
	_, _ = signInAndRegister(t, ts, newFakeKey(t, testOrigin))

	other := &client{t: t, base: ts.URL}
	var sess sessionResponse
	other.do("POST", "/api/signin", []byte(`{"username":"bob"}`), &sess)
	other.token = sess.Token
	var opts map[string]any
	other.do("POST", "/api/restore-key/registration/options", nil, &opts)
	evil := newFakeKey(t, "android:apk-key-hash:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if code := other.do("POST", "/api/restore-key/registration/verify", evil.create(t, opts), nil); code != 400 {
		t.Fatalf("registration from unknown app: %d, want 400", code)
	}
}

func TestChallengeIsSingleUse(t *testing.T) {
	ts := newTestServer(t)
	key := newFakeKey(t, testOrigin)
	_, _ = signInAndRegister(t, ts, key)

	fresh := &client{t: t, base: ts.URL}
	var opts map[string]any
	fresh.do("POST", "/api/restore-key/authentication/options", nil, &opts)
	assertion := key.get(t, opts)
	if code := fresh.do("POST", "/api/restore-key/authentication/verify", assertion, nil); code != 200 {
		t.Fatalf("first use: %d", code)
	}
	if code := fresh.do("POST", "/api/restore-key/authentication/verify", assertion, nil); code != 400 {
		t.Fatalf("replay: %d, want 400", code)
	}
}
