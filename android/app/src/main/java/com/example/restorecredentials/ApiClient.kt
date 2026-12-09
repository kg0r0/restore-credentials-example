package com.example.restorecredentials

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/** Calls the Go demo server. WebAuthn JSON is passed through as-is. */
class ApiClient(private val baseUrl: String) {

    suspend fun signIn(username: String): Session =
        toSession(post("/api/signin", JSONObject().put("username", username).toString()))

    suspend fun signOut(session: Session) {
        val body = JSONObject().put("restoreCredentialId", session.restoreCredentialId)
        post("/api/signout", body.toString(), session.token)
    }

    suspend fun registrationOptions(session: Session): String =
        post("/api/restore-key/registration/options", "", session.token)

    /** Returns the ID of the registered restore key. */
    suspend fun registrationVerify(session: Session, responseJson: String): String =
        JSONObject(post("/api/restore-key/registration/verify", responseJson, session.token))
            .getString("credentialId")

    suspend fun authenticationOptions(): String =
        post("/api/restore-key/authentication/options", "")

    suspend fun authenticationVerify(responseJson: String): Session =
        toSession(post("/api/restore-key/authentication/verify", responseJson))

    private fun toSession(json: String): Session {
        val o = JSONObject(json)
        return Session(
            token = o.getString("token"),
            username = o.getString("username"),
            restoreCredentialId = o.optString("credentialId").ifEmpty { null },
        )
    }

    private suspend fun post(path: String, body: String, token: String? = null): String =
        withContext(Dispatchers.IO) {
            val conn = URL(baseUrl + path).openConnection() as HttpURLConnection
            try {
                conn.requestMethod = "POST"
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", "application/json")
                token?.let { conn.setRequestProperty("Authorization", "Bearer $it") }
                conn.outputStream.use { it.write(body.toByteArray()) }

                val ok = conn.responseCode in 200..299
                val stream = if (ok) conn.inputStream else conn.errorStream
                val text = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
                if (!ok) error("HTTP ${conn.responseCode} $path: $text")
                text
            } finally {
                conn.disconnect()
            }
        }
}
