package com.yazilimbilgini.smartcp.core

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.util.concurrent.TimeUnit

/**
 * Thrown for anything the API refuses. [code] is the server's machine code so a
 * screen can react to the reason rather than the message text.
 */
class ApiException(
    val status: Int,
    val code: String,
    override val message: String,
) : Exception(message)

/**
 * Everything the app needs to reach one Smart CP installation. The mobile login
 * mirrors WHMCS's: a site address plus either a staff password or a machine API
 * token issued from Ayarlar → API anahtarları.
 */
data class Credentials(
    val siteUrl: String,
    val username: String,
    val accessToken: String? = null,
    val refreshToken: String? = null,
    val apiIdentifier: String? = null,
    val apiSecret: String? = null,
) {
    val usesApiToken: Boolean get() = !apiIdentifier.isNullOrEmpty()
}

/**
 * Talks to one Smart CP installation. Responses come back as [JSONObject] /
 * [JSONArray]: the API's envelope is shallow and the screens read a handful of
 * fields each, so a full serialization layer would cost more than it saves.
 */
class ApiClient {
    private val http = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .build()

    @Volatile
    private var credentials: Credentials? = null

    fun update(credentials: Credentials?) {
        this.credentials = credentials
    }

    fun current(): Credentials? = credentials

    companion object {
        /**
         * Normalises what the operator typed: a bare host, a trailing slash or a
         * pasted panel URL all resolve to the same API root.
         */
        fun baseUrl(raw: String): HttpUrl? {
            var text = raw.trim()
            if (text.isEmpty()) return null
            if (!text.startsWith("http://", true) && !text.startsWith("https://", true)) {
                text = "https://$text"
            }
            text = text.trimEnd('/')
            for (suffix in listOf("/admin", "/panel", "/api/v1")) {
                if (text.endsWith(suffix, ignoreCase = true)) {
                    text = text.dropLast(suffix.length)
                }
            }
            return "$text/api/v1/".toHttpUrlOrNull()
        }
    }

    // ---------------------------------------------------------------- calls

    suspend fun getObject(path: String, query: Map<String, String> = emptyMap()): JSONObject =
        request(path, "GET", query, null).let { asObject(it) }

    suspend fun getArray(path: String, query: Map<String, String> = emptyMap()): JSONArray =
        request(path, "GET", query, null).let { asArray(it) }

    suspend fun post(path: String, body: JSONObject): JSONObject =
        request(path, "POST", emptyMap(), body).let { asObject(it) }

    /** Exchanges a staff password for a session, returning the raw token pair. */
    suspend fun login(siteUrl: String, username: String, password: String): JSONObject {
        val base = baseUrl(siteUrl) ?: throw ApiException(0, "bad_url", "Site adresi geçersiz.")
        val body = JSONObject()
            .put("email", username)
            .put("password", password)

        val request = Request.Builder()
            .url(base.newBuilder().addPathSegments("auth/admin/login").build())
            .post(body.toString().toRequestBody(JSON))
            .build()
        return asObject(perform(request))
    }

    /** Confirms a machine credential can reach the admin API, returning /me. */
    suspend fun verifyApiToken(siteUrl: String, identifier: String, secret: String): JSONObject {
        val base = baseUrl(siteUrl) ?: throw ApiException(0, "bad_url", "Site adresi geçersiz.")
        val request = Request.Builder()
            .url(base.newBuilder().addPathSegments("me").build())
            .header("X-API-Identifier", identifier)
            .header("X-API-Secret", secret)
            .build()
        return asObject(perform(request))
    }

    // ------------------------------------------------------------ internals

    private suspend fun request(
        path: String,
        method: String,
        query: Map<String, String>,
        body: JSONObject?,
        allowRefresh: Boolean = true,
    ): Any {
        val credentials = this.credentials
            ?: throw ApiException(0, "not_configured", "Önce site adresi ve giriş bilgilerini girin.")
        val base = baseUrl(credentials.siteUrl)
            ?: throw ApiException(0, "bad_url", "Site adresi geçersiz.")

        val url = base.newBuilder().addPathSegments(path).apply {
            query.forEach { (key, value) -> addQueryParameter(key, value) }
        }.build()

        val builder = Request.Builder().url(url)
        if (body != null) {
            builder.method(method, body.toString().toRequestBody(JSON))
        } else if (method != "GET") {
            builder.method(method, "".toRequestBody(JSON))
        }

        if (credentials.usesApiToken) {
            builder.header("X-API-Identifier", credentials.apiIdentifier!!)
            builder.header("X-API-Secret", credentials.apiSecret ?: "")
        } else if (credentials.accessToken != null) {
            builder.header("Authorization", "Bearer ${credentials.accessToken}")
        }

        return try {
            perform(builder.build())
        } catch (error: ApiException) {
            // A session token lives 30 minutes; refresh once so the operator is
            // not bounced to the login screen mid-task.
            if (error.status == 401 && allowRefresh && !credentials.usesApiToken && refresh()) {
                request(path, method, query, body, allowRefresh = false)
            } else {
                throw error
            }
        }
    }

    private suspend fun refresh(): Boolean {
        val credentials = this.credentials ?: return false
        val token = credentials.refreshToken ?: return false
        val base = baseUrl(credentials.siteUrl) ?: return false

        val request = Request.Builder()
            .url(base.newBuilder().addPathSegments("auth/refresh").build())
            .post(JSONObject().put("refresh_token", token).toString().toRequestBody(JSON))
            .build()

        return try {
            val data = asObject(perform(request))
            this.credentials = credentials.copy(
                accessToken = data.optString("access_token").ifEmpty { null },
                refreshToken = data.optString("refresh_token").ifEmpty { null },
            )
            this.credentials?.let { onTokensRefreshed(it) }
            true
        } catch (_: ApiException) {
            false
        }
    }

    /** Set by the session so refreshed tokens reach storage. */
    var onTokensRefreshed: (Credentials) -> Unit = {}

    private suspend fun perform(request: Request): Any = withContext(Dispatchers.IO) {
        val response = try {
            http.newCall(request).execute()
        } catch (error: IOException) {
            throw ApiException(0, "network", "Sunucuya ulaşılamadı: ${error.message}")
        }

        response.use {
            val text = it.body?.string().orEmpty()
            if (!it.isSuccessful) {
                val message = runCatching {
                    JSONObject(text).getJSONObject("error")
                }.getOrNull()
                throw ApiException(
                    it.code,
                    message?.optString("code") ?: "http_${it.code}",
                    message?.optString("message") ?: "Sunucu ${it.code} yanıtı döndürdü.",
                )
            }

            val envelope = runCatching { JSONObject(text) }.getOrNull()
                ?: throw ApiException(it.code, "decode", "Sunucu yanıtı okunamadı.")
            when {
                envelope.isNull("data") -> JSONObject()
                envelope.opt("data") is JSONArray -> envelope.getJSONArray("data")
                else -> envelope.optJSONObject("data") ?: JSONObject()
            }
        }
    }

    private fun asObject(value: Any): JSONObject = value as? JSONObject
        ?: throw ApiException(0, "decode", "Beklenen kayıt yerine liste döndü.")

    private fun asArray(value: Any): JSONArray = value as? JSONArray ?: JSONArray()
}

private val JSON = "application/json; charset=utf-8".toMediaType()
