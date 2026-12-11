# API and request samples

The Go server's endpoints, with `curl` samples. See the [README](../README.md) for how to run the server.

| Endpoint | Session | Used for |
| --- | --- | --- |
| `POST /api/signin` | no | Demo sign-in with a user name |
| `GET /api/me` | yes | Check the session |
| `POST /api/signout` | yes | Sign out and deactivate the restore key |
| `POST /api/restore-key/registration/options` | yes | Options for `CreateRestoreCredentialRequest` |
| `POST /api/restore-key/registration/verify` | yes | Register `CreateRestoreCredentialResponse.responseJson` |
| `POST /api/restore-key/authentication/options` | no | Options for `GetRestoreCredentialOption` |
| `POST /api/restore-key/authentication/verify` | no | Sign in with `RestoreCredential.authenticationResponseJson` |

All endpoints take and return JSON. The WebAuthn options and responses are passed between the server and Credential Manager as they are. The samples below use `curl`; values are shortened.

## Sign in (demo)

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

## Create a restore key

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

## Sign in with the restore key (new device)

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

## Sign out

Pass the device's restore key to deactivate it on the server.

```sh
curl -X POST localhost:8080/api/signout -H "Authorization: Bearer $TOKEN" \
  -d '{"restoreCredentialId": "Wp6eoDBkXojT..."}'
```

The response is `204 No Content`.

## Errors

Errors return a 4xx status with a message. An unknown app origin, for example:

```json
{"error": "registration failed (origin \"android:apk-key-hash:AAAA...\"): Error validating origin: Expected Values: [https://example.com android:apk-key-hash:2jmj...], Received: android:apk-key-hash:AAAA..."}
```
