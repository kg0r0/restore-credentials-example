# Restore Credentials API Example

A minimal demo of the Android Credential Manager [Restore Credentials API](https://developer.android.com/identity/sign-in/restore-credentials) (restore keys).
It shows that when app data is restored to a new device, the user can be signed back in without typing anything.

- `server/`: Go backend (WebAuthn verification with [go-webauthn](https://github.com/go-webauthn/webauthn))
- `android/`: Android app in Kotlin

> This is an example. All data is kept in memory, and sign-in needs only a user name. Do not use it as is in production.

## How it works

A restore key is a WebAuthn public key credential, the same mechanism as passkeys. The server verifies it as an ordinary WebAuthn registration and authentication.

```
  Old device (app)        Credential Manager         Go server
  ================        ==================         =========

  1. Sign in and create a restore key
  ----------------------------------------------------------------------
  Sign in -------------------------------------------> POST /api/signin
          <------------------------------------------- token
  Get options ---------------------------------------> POST .../registration/options
          <------------------------------------------- creation options (challenge, user, ...)
  createCredential(
    CreateRestoreCredentialRequest) -->
                          creates the key pair,
                          keeps the private key
          <-- responseJson (public key, attestation)
  Register ------------------------------------------> POST .../registration/verify
                                                       verifies and stores the public key
          <------------------------------------------- credentialId

  2. Backup & restore
  ----------------------------------------------------------------------
  Old device ==== Google backup (cloud / device-to-device) ====> New device
                  The restore key moves; the app's session does not
                  (it is in noBackupFilesDir).

  New device (app)        Credential Manager         Go server
  ================        ==================         =========

  3. Launch with no session: sign in with the restore key
  ----------------------------------------------------------------------
  Get options ---------------------------------------> POST .../authentication/options
          <------------------------------------------- request options (challenge, empty allowCredentials)
  getCredential(
    GetRestoreCredentialOption) ----->
                          signs the challenge
                          silently (uv = false)
          <-- authenticationResponseJson
  Sign in -------------------------------------------> POST .../authentication/verify
                                                       finds the user by user handle,
                                                       checks the signature
          <------------------------------------------- new token: signed in

  4. Sign out
  ----------------------------------------------------------------------
  Sign out ------------------------------------------> POST /api/signout
                                                       deactivates the restore key
  clearCredentialState(
    TYPE_CLEAR_RESTORE_CREDENTIAL) -->
                          deletes the key
```

How restore keys differ from passkeys:

- Restore keys are used without user verification, so `uv` is `false` at authentication. The server does not require UV (`userVerification: "discouraged"`).
- On the new device the user is not known yet, so `allowCredentials` is empty and the key is authenticated as a discoverable credential.
- No Digital Asset Links file (`assetlinks.json`) is needed.

The session (token) is saved in `noBackupFilesDir`, which is excluded from backups. On the new device, the signed-in state comes back only through the restore key.

## Main files

| File | Contents |
| --- | --- |
| `server/handlers.go` | The API. Settings specific to restore keys are here |
| `server/store.go` | In-memory users, sessions and restore keys |
| `server/server_test.go` | Tests that play the device's part: register → restore → sign out |
| `android/.../RestoreCredentials.kt` | The three Credential Manager calls (create, get, clear) |
| `android/.../MainActivity.kt` | The whole demo flow |

## API and request samples

All endpoints take and return JSON. The WebAuthn options and responses are passed between the server and Credential Manager as they are. The samples below use `curl`; values are shortened.

### Sign in (demo)

```sh
curl -X POST localhost:8080/api/signin -d '{"username": "alice"}'
```

```json
{"token": "npRlk_DB31Y5...", "username": "alice"}
```

Endpoints that need a session take the token as `Authorization: Bearer <token>`.

```sh
curl localhost:8080/api/me -H "Authorization: Bearer $TOKEN"
```

```json
{"username": "alice"}
```

### Create a restore key

Get the creation options. The app passes this JSON to `CreateRestoreCredentialRequest(requestJson)`.

```sh
curl -X POST localhost:8080/api/restore-key/registration/options -H "Authorization: Bearer $TOKEN"
```

```json
{
  "rp": {"name": "Restore Credentials Demo", "id": "example.com"},
  "user": {"name": "alice", "displayName": "alice", "id": "r0bg2hOku6uU..."},
  "challenge": "QmYVo_-YOS6f...",
  "pubKeyCredParams": [{"type": "public-key", "alg": -7}, {"type": "public-key", "alg": -257}, "..."],
  "timeout": 300000,
  "authenticatorSelection": {"requireResidentKey": true, "residentKey": "required", "userVerification": "required"},
  "attestation": "none"
}
```

Send `CreateRestoreCredentialResponse.responseJson` back as the request body.

```sh
curl -X POST localhost:8080/api/restore-key/registration/verify -H "Authorization: Bearer $TOKEN" -d @response.json
```

```json
{
  "id": "Wp6eoDBkXojT...",
  "rawId": "Wp6eoDBkXojT...",
  "type": "public-key",
  "response": {
    "clientDataJSON": "eyJ0eXBlIjoid2ViYXV0aG4uY3JlYXRlIi...",
    "attestationObject": "o2NmbXRkbm9uZWdhdHRTdG10oGhhdXRoRGF0YV..."
  }
}
```

Response:

```json
{"credentialId": "Wp6eoDBkXojT..."}
```

### Sign in with the restore key (new device)

Get the request options. No session is needed. The app passes this JSON to `GetRestoreCredentialOption(requestJson)`.

```sh
curl -X POST localhost:8080/api/restore-key/authentication/options
```

```json
{"challenge": "guOIMy0u6o9X...", "timeout": 120000, "rpId": "example.com", "userVerification": "discouraged"}
```

Send `RestoreCredential.authenticationResponseJson` back as the request body.

```sh
curl -X POST localhost:8080/api/restore-key/authentication/verify -d @response.json
```

```json
{
  "id": "Wp6eoDBkXojT...",
  "rawId": "Wp6eoDBkXojT...",
  "type": "public-key",
  "response": {
    "clientDataJSON": "eyJ0eXBlIjoid2ViYXV0aG4uZ2V0Ii...",
    "authenticatorData": "o3mm9u6vuaVeN4wRgDTidR5oL6ufLTCr...",
    "signature": "MEUCIQDx...",
    "userHandle": "r0bg2hOku6uU..."
  }
}
```

Response: a new session on the new device.

```json
{"token": "Yk3Jw0b8...", "username": "alice", "credentialId": "Wp6eoDBkXojT..."}
```

### Sign out

Pass the device's restore key to deactivate it on the server.

```sh
curl -X POST localhost:8080/api/signout -H "Authorization: Bearer $TOKEN" \
  -d '{"restoreCredentialId": "Wp6eoDBkXojT..."}'
```

The response is `204 No Content`.

### Errors

Errors return a 4xx status with a message. An unknown app origin, for example:

```json
{"error": "registration failed (origin \"android:apk-key-hash:AAAA...\"): Error validating origin: Expected Values: [https://example.com android:apk-key-hash:2jmj...], Received: android:apk-key-hash:AAAA..."}
```

## Running it

### 1. Find the app's origin

Requests from an Android app carry the origin `android:apk-key-hash:<base64url of the signing certificate's SHA-256>`. For the debug signature:

```sh
keytool -list -v -keystore ~/.android/debug.keystore -alias androiddebugkey -storepass android | grep SHA256
cd server && go run ./cmd/apk-origin <the SHA256 value above>
# => android:apk-key-hash:...
```

If the origin does not match, the server's error log prints the origin it received, so you can also copy it from there.

### 2. Start the server

```sh
cd server
ANDROID_ORIGINS=android:apk-key-hash:... go run .
```

| Environment variable | Default | Description |
| --- | --- | --- |
| `ADDR` | `:8080` | Listen address |
| `RP_ID` | `example.com` | WebAuthn RP ID (a domain) |
| `RP_NAME` | `Restore Credentials Demo` | RP display name |
| `ANDROID_ORIGINS` | none | Allowed app origins (comma-separated) |

Tests: `cd server && go test ./...`

### 3. Run the app

Open `android/` in Android Studio and run it, or install it with the command below. From the emulator, the app connects to the host at `http://10.0.2.2:8080` (`SERVER_URL` in `app/build.gradle.kts`).

```sh
cd android && ./gradlew installDebug
```

The build runs on JDK 17 (set in `android/gradle/gradle-daemon-jvm.properties`), because the Android build fails on newer JDKs such as 27. Gradle picks up an installed JDK 17 automatically. If none is found, install one, for example `brew install --cask temurin@17`.

Device requirements: Android 9 or later, Google Play services 24.22 or later, a signed-in Google Account, and a screen lock (PIN, pattern or password).

### 4. Try a restore

1. Enter a user name in the app and tap **Sign in**. The log shows `Created restore key ...`.
2. Back up, reinstall the app and restore (see the [official testing guide](https://developer.android.com/identity/sign-in/test-restore-credentials)).

   ```sh
   adb shell bmgr enable true
   adb shell bmgr backupnow com.example.restorecredentials
   adb uninstall com.example.restorecredentials
   cd android && ./gradlew installDebug   # do not launch it yet
   adb shell bmgr list sets
   adb shell bmgr restore <token> com.example.restorecredentials
   ```

   **Backup App Data / Restore App Data** in Android Studio does the same.
3. Launch the app. The log shows `Signed in as ... with restore key ...` and you are signed in.
4. **Sign out** deletes the restore key on both the device and the server, so a reinstall no longer signs you in automatically.

## Left out

- **Restoring in a BackupAgent**: the official docs recommend restoring in `BackupAgent.onRestoreFinished()` and retrying in `Activity.onCreate()` if that fails. For simplicity, this demo restores only in `MainActivity.onCreate()`.
- **Persistence, real sign-in, HTTPS**: users and restore keys are lost when the server stops.
- **Separating restore keys from passkeys**: in production, store them apart from passkeys and never accept a restore key as a passkey.
