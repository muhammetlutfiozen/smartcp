package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yazilimbilgini.smartcp.core.ApiException
import com.yazilimbilgini.smartcp.core.Format
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.core.StatusLabel
import com.yazilimbilgini.smartcp.core.TicketDetail
import com.yazilimbilgini.smartcp.core.TicketMessage
import com.yazilimbilgini.smartcp.core.Tone
import com.yazilimbilgini.smartcp.ui.Badge
import com.yazilimbilgini.smartcp.ui.LoadableContent
import com.yazilimbilgini.smartcp.ui.rememberLoader
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable
fun TicketDetailScreen(session: Session, ticketId: Int) {
    val loader = rememberLoader(ticketId) {
        TicketDetail.from(session.api.getObject("admin/tickets/$ticketId"))
    }

    LoadableContent(loader, Modifier.fillMaxSize()) { ticket ->
        val scope = rememberCoroutineScope()
        var reply by remember { mutableStateOf("") }
        var internal by remember { mutableStateOf(false) }
        var close by remember { mutableStateOf(false) }
        var sending by remember { mutableStateOf(false) }
        var error by remember { mutableStateOf<String?>(null) }

        fun send() {
            if (reply.isBlank() || sending) return
            sending = true
            error = null
            scope.launch {
                try {
                    val body = JSONObject()
                        .put("message", reply.trim())
                        .put("internal", internal)
                        .put("close_ticket", close)
                    session.api.post("admin/tickets/$ticketId/reply", body)
                    reply = ""
                    internal = false
                    close = false
                    loader.reload()
                } catch (failure: ApiException) {
                    error = failure.message
                } catch (failure: Exception) {
                    error = failure.message ?: "Yanıt gönderilemedi."
                } finally {
                    sending = false
                }
            }
        }

        val (statusLabel, statusTone) = StatusLabel.ticket(ticket.status)
        val (priorityLabel, priorityTone) = StatusLabel.priority(ticket.priority)

        Column(Modifier.fillMaxSize().imePadding()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surface)
                    .padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    ticket.subject.ifEmpty { "(konusuz)" },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    listOf(ticket.number, ticket.client).filter { it.isNotEmpty() }
                        .joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Badge(statusLabel, statusTone)
                    if (ticket.priority.isNotEmpty()) Badge(priorityLabel, priorityTone)
                }
            }

            LazyColumn(
                modifier = Modifier.weight(1f),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                items(ticket.messages, key = { "${it.id}-${it.date}" }) { MessageBubble(it) }
            }

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surface)
                    .padding(12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                error?.let {
                    Text(it, color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall)
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(
                        selected = internal,
                        onClick = { internal = !internal },
                        label = { Text("Dahili not") },
                    )
                    FilterChip(
                        selected = close,
                        onClick = { close = !close },
                        label = { Text("Yanıtla ve kapat") },
                    )
                }
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.Bottom,
                ) {
                    OutlinedTextField(
                        value = reply,
                        onValueChange = { reply = it },
                        placeholder = {
                            Text(if (internal) "Yalnızca personelin göreceği not" else "Yanıtınız")
                        },
                        maxLines = 5,
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier.weight(1f),
                    )
                    IconButton(onClick = ::send, enabled = !sending && reply.isNotBlank()) {
                        if (sending) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(20.dp),
                                strokeWidth = 2.dp,
                            )
                        } else {
                            Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "Gönder")
                        }
                    }
                }
            }
        }
    }
}

/**
 * Staff messages sit on the right, the customer's on the left, and an internal
 * note is marked so it is never mistaken for something the customer saw.
 */
@Composable
private fun MessageBubble(message: TicketMessage) {
    val staff = message.fromStaff
    val background = when {
        message.internal -> MaterialTheme.colorScheme.secondaryContainer
        staff -> MaterialTheme.colorScheme.primaryContainer
        else -> MaterialTheme.colorScheme.surface
    }
    Column(
        modifier = Modifier.fillMaxWidth(),
        horizontalAlignment = if (staff) Alignment.End else Alignment.Start,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth(0.92f)
                .background(background, RoundedCornerShape(14.dp))
                .padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    message.author.ifEmpty { if (staff) "Personel" else "Müşteri" },
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    Format.dateTime(message.date),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (message.internal) Badge("Dahili not", Tone.WARNING)
            Text(message.body, style = MaterialTheme.typography.bodyMedium)
        }
    }
}
