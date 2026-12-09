package com.example.restorecredentials

import android.content.Context
import androidx.credentials.ClearCredentialStateRequest
import androidx.credentials.CreateRestoreCredentialRequest
import androidx.credentials.CreateRestoreCredentialResponse
import androidx.credentials.CredentialManager
import androidx.credentials.GetCredentialRequest
import androidx.credentials.GetRestoreCredentialOption
import androidx.credentials.RestoreCredential
import androidx.credentials.exceptions.NoCredentialException
import androidx.credentials.exceptions.restorecredential.E2eeUnavailableException

/** A thin wrapper around the three Credential Manager calls used for restore keys. */
class RestoreCredentials(private val context: Context) {
    private val credentialManager = CredentialManager.create(context)

    /**
     * Creates a restore key from the server's creation options and returns the
     * registration response JSON to send back to the server.
     */
    suspend fun create(requestJson: String): String {
        val response = try {
            credentialManager.createCredential(context, CreateRestoreCredentialRequest(requestJson))
        } catch (e: E2eeUnavailableException) {
            // No screen lock or backup is off: keep the key for device-to-device transfer only.
            credentialManager.createCredential(
                context,
                CreateRestoreCredentialRequest(requestJson, isCloudBackupEnabled = false),
            )
        }
        return (response as CreateRestoreCredentialResponse).responseJson
    }

    /**
     * Reads the restore key brought over from the old device and returns the
     * authentication response JSON, or null when there is none (e.g. a fresh install).
     */
    suspend fun get(requestJson: String): String? {
        return try {
            val request = GetCredentialRequest(listOf(GetRestoreCredentialOption(requestJson)))
            val response = credentialManager.getCredential(context, request)
            (response.credential as RestoreCredential).authenticationResponseJson
        } catch (e: NoCredentialException) {
            null
        }
    }

    /** Deletes the restore key from this device. Call it on sign-out. */
    suspend fun clear() {
        credentialManager.clearCredentialState(
            ClearCredentialStateRequest(ClearCredentialStateRequest.TYPE_CLEAR_RESTORE_CREDENTIAL),
        )
    }
}
