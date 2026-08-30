package com.yazilimbilgini.smartcp.core

import org.json.JSONArray
import org.json.JSONObject
import java.text.NumberFormat
import java.text.SimpleDateFormat
import java.util.Currency
import java.util.Locale
import java.util.TimeZone

// ------------------------------------------------------------------ records

data class Actor(
    val scope: String,
    val name: String,
    val email: String,
    val permissions: List<String>,
) {
    val isSuper: Boolean get() = permissions.contains("*")

    companion object {
        fun from(json: JSONObject): Actor {
            val holder = json.optJSONObject("actor") ?: json
            return Actor(
                scope = holder.optString("scope"),
                name = holder.optString("name"),
                email = holder.optString("email"),
                permissions = holder.optJSONArray("permissions").toStringList(),
            )
        }
    }
}

data class Dashboard(
    val currency: String,
    val incomeToday: String,
    val incomeMonth: String,
    val mrr: String,
    val overdue: String,
    val clients: Int,
    val activeServices: Int,
    val domains: Int,
    val pendingOrders: Int,
    val openTickets: Int,
    val overdueInvoices: Int,
    val serversDown: Int,
    val recentOrders: List<OrderSummary>,
    val recentTickets: List<TicketSummary>,
) {
    companion object {
        fun from(json: JSONObject): Dashboard {
            val income = json.optJSONObject("income") ?: JSONObject()
            val counts = json.optJSONObject("counts") ?: JSONObject()
            return Dashboard(
                currency = json.optString("currency", "TRY"),
                incomeToday = income.optString("today", "0"),
                incomeMonth = income.optString("this_month", "0"),
                mrr = income.optString("mrr", "0"),
                overdue = income.optString("overdue", "0"),
                clients = counts.optInt("clients"),
                activeServices = counts.optInt("active_services"),
                domains = counts.optInt("domains"),
                pendingOrders = counts.optInt("pending_orders"),
                openTickets = counts.optInt("open_tickets"),
                overdueInvoices = counts.optInt("overdue_invoices"),
                serversDown = counts.optInt("servers_down"),
                recentOrders = json.optJSONArray("recent_orders").map(OrderSummary::from),
                recentTickets = json.optJSONArray("recent_tickets").map(TicketSummary::from),
            )
        }
    }
}

data class OrderSummary(
    val id: Int,
    val number: String,
    val status: String,
    val date: String,
    val amount: String,
    val currency: String,
    val client: String,
) {
    companion object {
        fun from(json: JSONObject) = OrderSummary(
            id = json.optInt("id"),
            number = json.optString("number"),
            status = json.optString("status"),
            date = json.optString("date"),
            amount = json.optString("amount", "0"),
            currency = json.optString("currency", "TRY"),
            client = json.clientName(),
        )
    }
}

data class OrderDetail(
    val id: Int,
    val number: String,
    val status: String,
    val date: String,
    val amount: String,
    val currency: String,
    val paymentMethod: String,
    val notes: String,
    val invoiceId: Int,
    val client: String,
    val items: List<OrderLine>,
) {
    companion object {
        fun from(json: JSONObject) = OrderDetail(
            id = json.optInt("id"),
            number = json.optString("number"),
            status = json.optString("status"),
            date = json.optString("date"),
            amount = json.optString("amount", "0"),
            currency = json.optString("currency", "TRY"),
            paymentMethod = json.optString("payment_method"),
            notes = json.optString("notes"),
            invoiceId = json.optInt("invoice_id"),
            client = json.clientName(),
            items = json.optJSONArray("items").map(OrderLine::from),
        )
    }
}

data class OrderLine(val id: Int, val description: String, val amount: String, val domain: String) {
    companion object {
        fun from(json: JSONObject) = OrderLine(
            id = json.optInt("id"),
            description = json.optString("description"),
            amount = json.optString("amount", "0"),
            domain = json.optString("domain"),
        )
    }
}

data class TicketSummary(
    val id: Int,
    val number: String,
    val subject: String,
    val status: String,
    val priority: String,
    val client: String,
) {
    companion object {
        fun from(json: JSONObject) = TicketSummary(
            id = json.optInt("id"),
            number = json.optString("number"),
            subject = json.optString("subject"),
            status = json.optString("status"),
            priority = json.optString("priority"),
            client = json.clientName(),
        )
    }
}

data class TicketMessage(
    val id: Int,
    val author: String,
    val body: String,
    val date: String,
    val fromStaff: Boolean,
    val internal: Boolean,
)

data class TicketDetail(
    val id: Int,
    val number: String,
    val subject: String,
    val status: String,
    val priority: String,
    val client: String,
    val messages: List<TicketMessage>,
) {
    companion object {
        fun from(payload: JSONObject): TicketDetail {
            val json = payload.optJSONObject("ticket") ?: payload
            val client = json.clientName()
            val first = TicketMessage(
                id = 0,
                author = client.ifEmpty { "Müşteri" },
                body = json.optString("message"),
                date = json.optString("created_at"),
                fromStaff = false,
                internal = false,
            )
            val replies = json.optJSONArray("replies").map { reply ->
                val staff = !reply.isNull("admin_id")
                TicketMessage(
                    id = reply.optInt("id"),
                    author = reply.optString("name").ifEmpty {
                        if (staff) "Personel" else client.ifEmpty { "Müşteri" }
                    },
                    body = reply.optString("message"),
                    date = reply.optString("date"),
                    fromStaff = staff,
                    internal = reply.optBoolean("internal"),
                )
            }
            return TicketDetail(
                id = json.optInt("id"),
                number = json.optString("number"),
                subject = json.optString("subject"),
                status = json.optString("status"),
                priority = json.optString("priority"),
                client = client,
                messages = listOf(first) + replies,
            )
        }
    }
}

data class ClientRow(
    val id: Int,
    val number: String,
    val name: String,
    val email: String,
    val status: String,
    val credit: String,
    val currency: String,
) {
    companion object {
        fun from(json: JSONObject): ClientRow {
            val company = json.optString("company_name")
            val person = listOf(json.optString("first_name"), json.optString("last_name"))
                .filter { it.isNotEmpty() }.joinToString(" ")
            return ClientRow(
                id = json.optInt("id"),
                number = json.optString("client_number"),
                name = company.ifEmpty { person },
                email = json.optString("email"),
                status = json.optString("status"),
                credit = json.optString("credit", "0"),
                currency = json.optString("currency", "TRY"),
            )
        }
    }
}

data class InvoiceRow(
    val id: Int,
    val number: String,
    val status: String,
    val dueDate: String,
    val total: String,
    val currency: String,
    val client: String,
) {
    companion object {
        fun from(json: JSONObject) = InvoiceRow(
            id = json.optInt("id"),
            number = json.optString("number"),
            status = json.optString("status"),
            dueDate = json.optString("due_date"),
            total = json.optString("total", "0"),
            currency = json.optString("currency", "TRY"),
            client = json.clientName(),
        )
    }
}

// ----------------------------------------------------------------- helpers

/** Reads the nested client object every list row carries. */
private fun JSONObject.clientName(): String {
    val client = optJSONObject("client") ?: return ""
    val company = client.optString("company_name")
    if (company.isNotEmpty()) return company
    return listOf(client.optString("first_name"), client.optString("last_name"))
        .filter { it.isNotEmpty() }.joinToString(" ")
}

fun JSONArray?.toStringList(): List<String> {
    if (this == null) return emptyList()
    return (0 until length()).map { optString(it) }
}

fun <T> JSONArray?.map(transform: (JSONObject) -> T): List<T> {
    if (this == null) return emptyList()
    return (0 until length()).mapNotNull { index ->
        optJSONObject(index)?.let(transform)
    }
}

object Format {
    private val turkish = Locale.forLanguageTag("tr-TR")

    /** Renders a decimal string the API sends without going through a float. */
    fun money(amount: String, currency: String): String = runCatching {
        val formatter = NumberFormat.getCurrencyInstance(turkish)
        formatter.currency = Currency.getInstance(currency.ifEmpty { "TRY" })
        formatter.format(java.math.BigDecimal(amount))
    }.getOrElse { "$amount $currency" }

    private val parsers = listOf(
        "yyyy-MM-dd'T'HH:mm:ss.SSSSSSXXX",
        "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
        "yyyy-MM-dd'T'HH:mm:ssXXX",
    ).map { SimpleDateFormat(it, Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") } }

    private fun parse(value: String?): java.util.Date? {
        if (value.isNullOrEmpty()) return null
        for (parser in parsers) {
            runCatching { return parser.parse(value) }
        }
        return null
    }

    fun date(value: String?): String {
        val parsed = parse(value) ?: return "—"
        return SimpleDateFormat("d MMM yyyy", turkish).format(parsed)
    }

    fun dateTime(value: String?): String {
        val parsed = parse(value) ?: return "—"
        return SimpleDateFormat("d MMM yyyy HH:mm", turkish).format(parsed)
    }
}

enum class Tone { SUCCESS, WARNING, DANGER, INFO, NEUTRAL }

/**
 * Maps the API's machine statuses to the same Turkish wording the web panel
 * uses, so staff who use both never see two names for one state.
 */
object StatusLabel {
    fun order(status: String): Pair<String, Tone> = when (status) {
        "pending" -> "Beklemede" to Tone.WARNING
        "active" -> "Aktif" to Tone.SUCCESS
        "fraud" -> "Dolandırıcılık" to Tone.DANGER
        "cancelled" -> "İptal" to Tone.NEUTRAL
        else -> status to Tone.NEUTRAL
    }

    fun ticket(status: String): Pair<String, Tone> = when (status) {
        "open" -> "Açık" to Tone.WARNING
        "answered" -> "Yanıtlandı" to Tone.SUCCESS
        "customer_reply" -> "Müşteri yanıtı" to Tone.DANGER
        "in_progress" -> "İşlemde" to Tone.INFO
        "on_hold" -> "Beklemede" to Tone.NEUTRAL
        "closed" -> "Kapalı" to Tone.NEUTRAL
        else -> status to Tone.NEUTRAL
    }

    fun invoice(status: String): Pair<String, Tone> = when (status) {
        "paid" -> "Ödendi" to Tone.SUCCESS
        "unpaid" -> "Ödenmedi" to Tone.WARNING
        "overdue", "collections" -> "Gecikmiş" to Tone.DANGER
        "cancelled" -> "İptal" to Tone.NEUTRAL
        "refunded" -> "İade" to Tone.INFO
        else -> status to Tone.NEUTRAL
    }

    fun client(status: String): Pair<String, Tone> = when (status) {
        "active" -> "Aktif" to Tone.SUCCESS
        "inactive" -> "Pasif" to Tone.NEUTRAL
        "closed" -> "Kapalı" to Tone.DANGER
        else -> status to Tone.NEUTRAL
    }

    fun priority(value: String): Pair<String, Tone> = when (value) {
        "high" -> "Yüksek" to Tone.DANGER
        "medium" -> "Orta" to Tone.INFO
        "low" -> "Düşük" to Tone.NEUTRAL
        else -> value to Tone.NEUTRAL
    }
}
