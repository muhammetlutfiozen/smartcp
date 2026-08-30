package com.yazilimbilgini.smartcp.core

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.launch

/**
 * Persists the connection. App-private preferences are the storage: on any
 * device this app supports they sit inside the app sandbox on file-based
 * encrypted storage, and they are excluded from cloud backup in the manifest so
 * a credential never leaves the device it was entered on.
 */
class SessionStore(context: Context) {
    private val prefs: SharedPreferences =
        context.getSharedPreferences("smartcp.session", Context.MODE_PRIVATE)

    fun load(): Credentials? {
        val site = prefs.getString("site_url", null)?.takeIf { it.isNotEmpty() } ?: return null
        val credentials = Credentials(
            siteUrl = site,
            username = prefs.getString("username", "").orEmpty(),
            accessToken = prefs.getString("access_token", null),
            refreshToken = prefs.getString("refresh_token", null),
            apiIdentifier = prefs.getString("api_identifier", null),
            apiSecret = prefs.getString("api_secret", null),
        )
        // Without either credential style there is no usable session.
        if (credentials.accessToken == null && !credentials.usesApiToken) return null
        return credentials
    }

    fun save(credentials: Credentials) {
        prefs.edit {
            putString("site_url", credentials.siteUrl)
            putString("username", credentials.username)
            putString("access_token", credentials.accessToken)
            putString("refresh_token", credentials.refreshToken)
            putString("api_identifier", credentials.apiIdentifier)
            putString("api_secret", credentials.apiSecret)
        }
    }

    fun clear() = prefs.edit { clear() }
}

/**
 * The app's single source of truth for "who is signed in and where". Screens
 * observe it; the API client is configured from it.
 */
class Session(private val store: SessionStore) : ViewModel() {
    var credentials by mutableStateOf<Credentials?>(null)
        private set
    var actor by mutableStateOf<Actor?>(null)
        private set
    var signingIn by mutableStateOf(false)
        private set
    var loginError by mutableStateOf<String?>(null)

    val api = ApiClient()

    val isSignedIn: Boolean get() = credentials != null
    val siteHost: String
        get() = credentials?.siteUrl?.let { ApiClient.baseUrl(it)?.host } ?: ""

    init {
        api.onTokensRefreshed = { store.save(it) }
        store.load()?.let { stored ->
            credentials = stored
            api.update(stored)
            viewModelScope.launch {
                try {
                    actor = Actor.from(api.getObject("me"))
                } catch (error: ApiException) {
                    // A revoked token or a deleted account would otherwise leave
                    // every screen stuck on an error it cannot recover from.
                    if (error.status == 401 || error.status == 403) signOut()
                } catch (_: Exception) {
                    // A network blip is not a reason to drop the session.
                }
            }
        }
    }

    /**
     * Accepts the WHMCS-style form: a site address plus either staff
     * credentials or an API token. A supplied token wins, because it is the
     * credential the operator deliberately chose for this device.
     */
    fun signIn(site: String, username: String, password: String, apiToken: String) {
        if (signingIn) return
        signingIn = true
        loginError = null

        viewModelScope.launch {
            try {
                val token = apiToken.trim()
                if (token.isNotEmpty()) {
                    val parts = token.split(":", limit = 2)
                    if (parts.size != 2 || parts.any { it.isEmpty() }) {
                        loginError = "API token biçimi kimlik:gizli-anahtar olmalıdır."
                        return@launch
                    }
                    val who = Actor.from(api.verifyApiToken(site, parts[0], parts[1]))
                    finish(
                        Credentials(
                            siteUrl = site,
                            username = who.name,
                            apiIdentifier = parts[0],
                            apiSecret = parts[1],
                        ),
                        who,
                    )
                    return@launch
                }

                if (username.isEmpty() || password.isEmpty()) {
                    loginError = "Kullanıcı adı ve parola gerekli."
                    return@launch
                }

                val result = api.login(site, username, password)
                if (result.optBoolean("requires_2fa")) {
                    loginError = "Bu hesapta iki adımlı doğrulama açık. " +
                        "Mobil giriş için Ayarlar → API anahtarları'ndan bir token üretin."
                    return@launch
                }

                val credentials = Credentials(
                    siteUrl = site,
                    username = username,
                    accessToken = result.optString("access_token").ifEmpty { null },
                    refreshToken = result.optString("refresh_token").ifEmpty { null },
                )
                api.update(credentials)

                val who = Actor.from(api.getObject("me"))
                if (who.scope != "admin" && who.scope != "api") {
                    loginError = "Bu uygulama yönetim hesapları içindir."
                    return@launch
                }
                finish(credentials, who)
            } catch (error: ApiException) {
                loginError = error.message
            } catch (error: Exception) {
                loginError = error.message ?: "Beklenmeyen bir hata oluştu."
            } finally {
                signingIn = false
            }
        }
    }

    private fun finish(credentials: Credentials, who: Actor) {
        store.save(credentials)
        api.update(credentials)
        this.credentials = credentials
        this.actor = who
    }

    fun signOut() {
        store.clear()
        api.update(null)
        credentials = null
        actor = null
    }

    class Factory(private val context: Context) : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T =
            Session(SessionStore(context.applicationContext)) as T
    }
}
