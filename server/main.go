// Command server is a demo relying party for the Android Credential Manager
// Restore Credentials API (restore keys).
//
// Environment variables:
//
//	ADDR             listen address (default ":8080")
//	RP_ID            WebAuthn relying party ID, a domain (default "example.com")
//	RP_NAME          relying party display name (default "Restore Credentials Demo")
//	ANDROID_ORIGINS  comma-separated app origins, "android:apk-key-hash:<base64url SHA-256 of signing cert>"
//	                 (compute one with: go run ./cmd/apk-origin <SHA-256 fingerprint>)
package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/go-webauthn/webauthn/webauthn"
)

func main() {
	addr := getenv("ADDR", ":8080")
	rpID := getenv("RP_ID", "example.com")
	rpName := getenv("RP_NAME", "Restore Credentials Demo")
	origins := splitList(os.Getenv("ANDROID_ORIGINS"))

	wa, err := newWebAuthn(rpID, rpName, origins)
	if err != nil {
		log.Fatalf("webauthn config: %v", err)
	}
	if len(origins) == 0 {
		log.Printf("WARNING: ANDROID_ORIGINS is empty; every app request will fail origin checks. " +
			"The rejected origin is printed in the error log, so you can copy it from there.")
	}

	log.Printf("listening on %s (rpId=%s, androidOrigins=%v)", addr, rpID, origins)
	srv := &Server{webauthn: wa, store: NewStore()}
	log.Fatal(http.ListenAndServe(addr, srv.Routes()))
}

func newWebAuthn(rpID, rpName string, androidOrigins []string) (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPID:          rpID,
		RPDisplayName: rpName,
		// A web origin for the same RP ID. Not used by the Android app, but go-webauthn
		// requires at least one.
		RPOrigins: []string{"https://" + rpID},
		// Android apps send "android:apk-key-hash:..." as the clientDataJSON origin.
		RPOpaqueOrigins: androidOrigins,
	})
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
