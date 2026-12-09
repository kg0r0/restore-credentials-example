package com.example.restorecredentials

import android.os.Bundle
import android.widget.Button
import android.widget.EditText
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.launch

/**
 * The whole demo flow:
 *
 * 1. Sign in        -> create a restore key and register it with the server.
 * 2. Move to a new device (backup & restore) and launch the app.
 * 3. No session yet -> read the restore key and sign in with it, without any input.
 * 4. Sign out       -> delete the restore key on the device and on the server.
 */
class MainActivity : ComponentActivity() {
    private val api = ApiClient(BuildConfig.SERVER_URL)
    private val restoreCredentials by lazy { RestoreCredentials(this) }
    private val sessionStore by lazy { SessionStore(this) }

    private lateinit var status: TextView
    private lateinit var username: EditText
    private lateinit var log: TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)
        status = findViewById(R.id.status)
        username = findViewById(R.id.username)
        log = findViewById(R.id.log)
        findViewById<Button>(R.id.sign_in).setOnClickListener { launchStep { signIn() } }
        findViewById<Button>(R.id.sign_out).setOnClickListener { launchStep { signOut() } }

        launchStep {
            val session = sessionStore.load()
            when {
                // Signed in, but no restore key yet (e.g. sign-in happened before the app supported it).
                session != null && session.restoreCredentialId == null -> createRestoreKey(session)
                // Not signed in: maybe this is a new device restored from an old one.
                session == null -> signInWithRestoreKey()
            }
        }
    }

    private suspend fun signIn() {
        val session = api.signIn(username.text.toString())
        sessionStore.save(session)
        log("Signed in as ${session.username}")
        createRestoreKey(session)
    }

    private suspend fun createRestoreKey(session: Session) {
        val options = api.registrationOptions(session)
        val response = restoreCredentials.create(options)
        val credentialId = api.registrationVerify(session, response)
        sessionStore.save(session.copy(restoreCredentialId = credentialId))
        log("Created restore key $credentialId")
    }

    private suspend fun signInWithRestoreKey() {
        val options = api.authenticationOptions()
        val response = restoreCredentials.get(options)
        if (response == null) {
            log("No restore key on this device. Please sign in.")
            return
        }
        val session = api.authenticationVerify(response)
        sessionStore.save(session)
        log("Signed in as ${session.username} with restore key ${session.restoreCredentialId}")
    }

    private suspend fun signOut() {
        val session = sessionStore.load() ?: return
        api.signOut(session)
        restoreCredentials.clear()
        sessionStore.clear()
        log("Signed out and deleted the restore key")
    }

    /** Runs a step in the background, logs any error, then refreshes the screen. */
    private fun launchStep(step: suspend () -> Unit) {
        lifecycleScope.launch {
            try {
                step()
            } catch (e: Exception) {
                log("Error: ${e.message}")
            }
            render()
        }
    }

    private fun render() {
        val session = sessionStore.load()
        status.text = if (session == null) "Signed out" else "Signed in as ${session.username}"
    }

    private fun log(message: String) {
        log.append(message + "\n")
    }
}
