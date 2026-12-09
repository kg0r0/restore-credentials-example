# Restore Credentials API Example

A minimal demo of the Android Credential Manager [Restore Credentials API](https://developer.android.com/identity/sign-in/restore-credentials) (restore keys).
It shows that when app data is restored to a new device, the user can be signed back in without typing anything.

- `server/`: Go backend (WebAuthn verification with [go-webauthn](https://github.com/go-webauthn/webauthn))
- `android/`: Android app in Kotlin

> This is an example. All data is kept in memory, and sign-in needs only a user name. Do not use it as is in production.

## How it works

A restore key is a WebAuthn public key credential, the same mechanism as passkeys. The server verifies it as an ordinary WebAuthn registration and authentication.

```
[Old device] Sign in
   └─ POST /api/restore-key/registration/options    → CreateRestoreCredentialRequest(requestJson)
   └─ POST /api/restore-key/registration/verify     ← send responseJson; the server stores the public key

        ── Backup & restore (the restore key moves to the new device) ──

[New device] Launch with no session
   └─ POST /api/restore-key/authentication/options  → GetRestoreCredentialOption(requestJson)
   └─ POST /api/restore-key/authentication/verify   ← send authenticationResponseJson; the server issues a session

[Sign out]
   └─ POST /api/signout (deactivates the restore key) + ClearCredentialStateRequest(TYPE_CLEAR_RESTORE_CREDENTIAL)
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
