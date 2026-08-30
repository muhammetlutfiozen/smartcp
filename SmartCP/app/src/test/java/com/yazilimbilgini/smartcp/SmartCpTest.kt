package com.yazilimbilgini.smartcp

import com.yazilimbilgini.smartcp.core.ApiClient
import com.yazilimbilgini.smartcp.core.Actor
import com.yazilimbilgini.smartcp.core.ClientRow
import com.yazilimbilgini.smartcp.core.Credentials
import com.yazilimbilgini.smartcp.core.Dashboard
import com.yazilimbilgini.smartcp.core.OrderDetail
import com.yazilimbilgini.smartcp.core.Format
import com.yazilimbilgini.smartcp.core.InvoiceRow
import com.yazilimbilgini.smartcp.core.OrderSummary
import com.yazilimbilgini.smartcp.core.StatusLabel
import com.yazilimbilgini.smartcp.core.TicketDetail
import com.yazilimbilgini.smartcp.core.TicketSummary
import com.yazilimbilgini.smartcp.core.map
import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import java.util.concurrent.TimeUnit

/**
 * URL normalisation is what stands between "the operator typed it wrong" and
 * "the app cannot connect", so it is worth pinning down.
 */
class BaseUrlTest {
    @Test fun addsSchemeAndApiRoot() {
        assertEquals(
            "https://panel.ornek.com/api/v1/",
            ApiClient.baseUrl("panel.ornek.com").toString(),
        )
    }

    @Test fun keepsAnExplicitScheme() {
        assertEquals(
            "http://localhost:8099/api/v1/",
            ApiClient.baseUrl("http://localhost:8099").toString(),
        )
    }

    @Test fun stripsTrailingSlashes() {
        assertEquals(
            "https://panel.ornek.com/api/v1/",
            ApiClient.baseUrl("https://panel.ornek.com///").toString(),
        )
    }

    @Test fun toleratesAPastedPanelPath() {
        // Operators copy the address bar, which usually reads .../admin.
        assertEquals(
            "https://panel.ornek.com/api/v1/",
            ApiClient.baseUrl("https://panel.ornek.com/admin").toString(),
        )
        assertEquals(
            "https://panel.ornek.com/api/v1/",
            ApiClient.baseUrl("https://panel.ornek.com/api/v1").toString(),
        )
    }

    @Test fun rejectsEmptyInput() {
        assertEquals(null, ApiClient.baseUrl("   "))
    }
}

/** Money and dates arrive as strings; these assert the app never mangles them. */
class FormatTest {
    @Test fun formatsTurkishLira() {
        assertTrue(Format.money("1234.5", "TRY").contains("1.234,50"))
    }

    @Test fun survivesAnUnparseableAmount() {
        assertEquals("abc TRY", Format.money("abc", "TRY"))
    }

    @Test fun readsBothIsoPrecisions() {
        // The API sends both fractional and plain second precision.
        assertFalse(Format.date("2026-08-30T07:42:31.917000Z") == "—")
        assertFalse(Format.date("2026-08-30T07:42:31Z") == "—")
        assertEquals("—", Format.date(null))
    }
}

/**
 * Status wording must match the web panel exactly; a mismatch confuses staff
 * who use both.
 */
class StatusLabelTest {
    @Test fun mapsKnownStatuses() {
        assertEquals("Beklemede", StatusLabel.order("pending").first)
        assertEquals("Müşteri yanıtı", StatusLabel.ticket("customer_reply").first)
        assertEquals("Ödendi", StatusLabel.invoice("paid").first)
        assertEquals("Kapalı", StatusLabel.client("closed").first)
    }

    @Test fun passesUnknownStatusesThrough() {
        assertEquals("beklenmeyen", StatusLabel.order("beklenmeyen").first)
    }
}

/** Rows carry a nested client object whose shape differs per record type. */
class ParsingTest {
    @Test fun prefersCompanyOverPersonalName() {
        val json = JSONObject(
            """{"id":3,"number":"SP-1","status":"pending","client":
               {"first_name":"Ada","last_name":"Yılmaz","company_name":"Ornek A.Ş."}}"""
        )
        assertEquals("Ornek A.Ş.", OrderSummary.from(json).client)
    }

    @Test fun fallsBackToThePersonalName() {
        val json = JSONObject(
            """{"id":3,"client":{"first_name":"Ada","last_name":"Yılmaz","company_name":""}}"""
        )
        assertEquals("Ada Yılmaz", OrderSummary.from(json).client)
    }

    @Test fun putsTheOpeningMessageFirstInAThread() {
        val json = JSONObject(
            """{"ticket":{"id":9,"subject":"Yavaş site","message":"Merhaba",
                "created_at":"2026-08-30T07:42:31Z","status":"open",
                "client":{"first_name":"Ada","last_name":"Yılmaz"},
                "replies":[{"id":4,"admin_id":2,"name":"Destek","message":"Bakıyoruz",
                            "date":"2026-08-30T08:00:00Z","internal":false}]}}"""
        )
        val ticket = TicketDetail.from(json)
        assertEquals(2, ticket.messages.size)
        assertEquals("Merhaba", ticket.messages[0].body)
        assertFalse(ticket.messages[0].fromStaff)
        assertTrue(ticket.messages[1].fromStaff)
    }

    @Test fun survivesMissingCollections() {
        // A ticket with no replies and an order with no items must not throw.
        assertEquals(1, TicketDetail.from(JSONObject("""{"id":1}""")).messages.size)
        assertEquals(0, Dashboard.from(JSONObject("{}")).recentOrders.size)
    }
}

/**
 * These run against a Smart CP instance on localhost:8099. They are the only
 * check that the parsers match what the server actually sends, so they skip
 * rather than fail when no server is running.
 */
class LiveApiTest {
    private val site = "http://localhost:8099"
    private val username = "admin@smartcp.local"
    private val password = "SmokeTest!2026"

    private fun serverIsUp(): Boolean = runCatching {
        val client = OkHttpClient.Builder()
            .connectTimeout(2, TimeUnit.SECONDS)
            .readTimeout(3, TimeUnit.SECONDS)
            .build()
        client.newCall(Request.Builder().url("$site/api/v1/health").build())
            .execute().use { it.isSuccessful }
    }.getOrDefault(false)

    private fun signedIn(): ApiClient {
        val api = ApiClient()
        val result = runBlocking { api.login(site, username, password) }
        api.update(
            Credentials(
                siteUrl = site,
                username = username,
                accessToken = result.optString("access_token"),
                refreshToken = result.optString("refresh_token"),
            )
        )
        return api
    }

    @Test fun signsInAndReadsTheDashboard() {
        assumeTrue(serverIsUp())
        val api = signedIn()
        runBlocking {
            val me = Actor.from(api.getObject("me"))
            assertEquals("admin", me.scope)

            val dashboard = Dashboard.from(api.getObject("admin/dashboard"))
            assertTrue(dashboard.currency.isNotEmpty())
            assertTrue(dashboard.clients >= 0)
            assertTrue(dashboard.mrr.isNotEmpty())
        }
    }

    @Test fun readsEveryListScreen() {
        assumeTrue(serverIsUp())
        val api = signedIn()
        val page = mapOf("per_page" to "5")
        runBlocking {
            // A field rename on the server shows up here rather than as an
            // empty screen on a phone.
            api.getArray("admin/orders", page).map(OrderSummary::from)
            api.getArray("admin/tickets", page).map(TicketSummary::from)
            api.getArray("admin/clients", page).map(ClientRow::from)
            api.getArray("admin/invoices", page).map(InvoiceRow::from)
        }
    }

    @Test fun readsTheDetailScreens() {
        assumeTrue(serverIsUp())
        val api = signedIn()
        val page = mapOf("per_page" to "1")
        runBlocking {
            // The detail parsers unwrap a differently shaped payload than the
            // lists do, so they are worth exercising against real records.
            api.getArray("admin/orders", page).map(OrderSummary::from).firstOrNull()?.let {
                val order = OrderDetail.from(api.getObject("admin/orders/${it.id}"))
                assertEquals(it.id, order.id)
            }
            api.getArray("admin/tickets", page).map(TicketSummary::from).firstOrNull()?.let {
                val ticket = TicketDetail.from(api.getObject("admin/tickets/${it.id}"))
                assertEquals(it.id, ticket.id)
                // Every thread starts with the customer's opening message.
                assertTrue(ticket.messages.isNotEmpty())
            }
        }
    }

    @Test fun rejectsABadPassword() {
        assumeTrue(serverIsUp())
        val api = ApiClient()
        val failed = runCatching { runBlocking { api.login(site, username, "yanlış") } }
        assertTrue(failed.isFailure)
    }
}
