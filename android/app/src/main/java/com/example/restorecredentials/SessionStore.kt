package com.example.restorecredentials

import android.content.Context
import org.json.JSONObject
import java.io.File

data class Session(
    val token: String,
    val username: String,
    /** The restore key on this device, or null if none has been created yet. */
    val restoreCredentialId: String?,
)

/**
 * Keeps the session in noBackupFilesDir, so it is never copied to a new device.
 * On the new device, the session comes back only through the restore key.
 */
class SessionStore(context: Context) {
    private val file = File(context.noBackupFilesDir, "session.json")

    fun load(): Session? {
        if (!file.exists()) return null
        val o = JSONObject(file.readText())
        return Session(
            token = o.getString("token"),
            username = o.getString("username"),
            restoreCredentialId = o.optString("restoreCredentialId").ifEmpty { null },
        )
    }

    fun save(session: Session) {
        val o = JSONObject()
            .put("token", session.token)
            .put("username", session.username)
            .put("restoreCredentialId", session.restoreCredentialId)
        file.writeText(o.toString())
    }

    fun clear() {
        file.delete()
    }
}
