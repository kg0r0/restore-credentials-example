# Restore Credentials API Example

A minimal demo of the Android Credential Manager [Restore Credentials API](https://developer.android.com/identity/sign-in/restore-credentials) (restore keys).
It shows that when app data is restored to a new device, the user can be signed back in without typing anything.

- `server/`: Go backend (WebAuthn verification with [go-webauthn](https://github.com/go-webauthn/webauthn))
- `android/`: Android app in Kotlin

> This is an example. All data is kept in memory, and sign-in needs only a user name. Do not use it as is in production.

## How it works

A restore key is a WebAuthn public key credential, the same mechanism as passkeys. The server verifies it as an ordinary WebAuthn registration and authentication.

```
 Old Android device                                         Backend
 (app + Credential Manager)                                    (Go)
  |                                                             |
  |  == 1. Sign in =============================================|
  |                                                             |
  |  POST /api/signin                                           |
  |  body: {username}                                           |
  |------------------------------------------------------------>|
  |  {token}                                                    |
  |<------------------------------------------------------------|
  |                                                             |
  |  == 2. Create a restore key ================================|
  |                                                             |
  |  POST /api/restore-key/registration/options                 |
  |------------------------------------------------------------>|
  |  creation options {challenge, user, rp, ...}                |
  |<------------------------------------------------------------|
  |  [device] createCredential(                                 |
  |             CreateRestoreCredentialRequest)                 |
  |           -> creates a key pair silently (no UI)            |
  |  POST /api/restore-key/registration/verify                  |
  |  body: CreateRestoreCredentialResponse.responseJson         |
  |------------------------------------------------------------>|
  |  [server] verifies challenge, origin and RP ID,             |
  |           stores the public key                             |
  |  {credentialId}                                             |
  |<------------------------------------------------------------|
  |                                                             |

 3. Back up and restore with Google backup:
    the restore key moves to the new device, the session does not.

 New Android device                                         Backend
 (app + Credential Manager)                                    (Go)
  |                                                             |
  |  == 4. Launch with no session ==============================|
  |                                                             |
  |  POST /api/restore-key/authentication/options               |
  |------------------------------------------------------------>|
  |  request options {challenge, rpId}                          |
  |<------------------------------------------------------------|
  |  [device] getCredential(                                    |
  |             GetRestoreCredentialOption)                     |
  |           -> signs the challenge silently (uv = false)      |
  |  POST /api/restore-key/authentication/verify                |
  |  body: RestoreCredential.authenticationResponseJson         |
  |------------------------------------------------------------>|
  |  [server] finds the user by the user handle,                |
  |           checks the signature                              |
  |  {token} -> signed in                                       |
  |<------------------------------------------------------------|
  |                                                             |
  |  == 5. Sign out ============================================|
  |                                                             |
  |  POST /api/signout                                          |
  |  body: {restoreCredentialId}                                |
  |------------------------------------------------------------>|
  |  [server] deactivates the restore key                       |
  |  204 No Content                                             |
  |<------------------------------------------------------------|
  |  [device] clearCredentialState(                             |
  |             TYPE_CLEAR_RESTORE_CREDENTIAL)                  |
  |           -> deletes the restore key                        |
  |                                                             |
```

Request and response samples for each endpoint are in [docs/api.md](docs/api.md).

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

Sign in in the app, then back up, reinstall and restore. When the app launches again, it signs in by itself with the restore key. The steps, for an emulator or a real device, are in [docs/testing.md](docs/testing.md).

## More docs

- [docs/api.md](docs/api.md): the API with request and response samples
- [docs/testing.md](docs/testing.md): how to test a backup and restore, and troubleshooting

## Left out

- **Restoring in a BackupAgent**: the official docs recommend restoring in `BackupAgent.onRestoreFinished()` and retrying in `Activity.onCreate()` if that fails. For simplicity, this demo restores only in `MainActivity.onCreate()`.
- **Persistence, real sign-in, HTTPS**: users and restore keys are lost when the server stops.
- **Separating restore keys from passkeys**: in production, store them apart from passkeys and never accept a restore key as a passkey.
