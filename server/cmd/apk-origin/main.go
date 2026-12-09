// Command apk-origin turns an APK signing certificate SHA-256 fingerprint
// (as printed by keytool or ./gradlew signingReport) into the origin an Android
// app sends in clientDataJSON: "android:apk-key-hash:<base64url, no padding>".
//
//	go run ./cmd/apk-origin AB:CD:EF:...
package main

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: apk-origin <SHA-256 fingerprint, e.g. AB:CD:...>")
		os.Exit(2)
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(os.Args[1]), ":", ""))
	if err != nil || len(raw) != 32 {
		fmt.Fprintln(os.Stderr, "not a SHA-256 fingerprint (32 bytes in hex)")
		os.Exit(1)
	}
	fmt.Println("android:apk-key-hash:" + base64.RawURLEncoding.EncodeToString(raw))
}
