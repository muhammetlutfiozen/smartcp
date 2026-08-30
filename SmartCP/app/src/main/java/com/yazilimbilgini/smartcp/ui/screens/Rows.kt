package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yazilimbilgini.smartcp.core.ClientRow as ClientRecord
import com.yazilimbilgini.smartcp.core.Format
import com.yazilimbilgini.smartcp.core.InvoiceRow as InvoiceRecord
import com.yazilimbilgini.smartcp.core.OrderSummary
import com.yazilimbilgini.smartcp.core.StatusLabel
import com.yazilimbilgini.smartcp.core.TicketSummary
import com.yazilimbilgini.smartcp.core.Tone
import com.yazilimbilgini.smartcp.ui.Badge

/** One row shell so every list on every screen lines up the same way. */
@Composable
private fun RowCard(
    modifier: Modifier = Modifier,
    content: @Composable RowScope.() -> Unit,
) {
    Card(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        elevation = CardDefaults.cardElevation(defaultElevation = 0.dp),
    ) {
        Row(
            modifier = Modifier.padding(14.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) { content() }
    }
}

@Composable
private fun Primary(text: String) = Text(
    text,
    style = MaterialTheme.typography.bodyLarge,
    fontWeight = FontWeight.SemiBold,
    maxLines = 1,
    overflow = TextOverflow.Ellipsis,
)

@Composable
private fun Secondary(text: String) = Text(
    text,
    style = MaterialTheme.typography.bodySmall,
    color = MaterialTheme.colorScheme.onSurfaceVariant,
    maxLines = 1,
    overflow = TextOverflow.Ellipsis,
)

@Composable
fun OrderRow(order: OrderSummary, modifier: Modifier = Modifier) {
    val (label, tone) = StatusLabel.order(order.status)
    RowCard(modifier) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Primary(order.number.ifEmpty { "#${order.id}" })
            Secondary(order.client.ifEmpty { "—" })
            Secondary(Format.date(order.date))
        }
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                Format.money(order.amount, order.currency),
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
            )
            Badge(label, tone)
        }
    }
}

@Composable
fun TicketRow(ticket: TicketSummary, modifier: Modifier = Modifier) {
    val (label, tone) = StatusLabel.ticket(ticket.status)
    val (priority, priorityTone) = StatusLabel.priority(ticket.priority)
    RowCard(modifier) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Primary(ticket.subject.ifEmpty { "(konusuz)" })
            Secondary(
                listOf(ticket.number, ticket.client).filter { it.isNotEmpty() }.joinToString(" · ")
            )
        }
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Badge(label, tone)
            if (ticket.priority.isNotEmpty()) Badge(priority, priorityTone)
        }
    }
}

@Composable
fun ClientRow(client: ClientRecord, modifier: Modifier = Modifier) {
    val (label, tone) = StatusLabel.client(client.status)
    RowCard(modifier) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Primary(client.name.ifEmpty { client.email })
            Secondary(client.email)
            Secondary(client.number)
        }
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Badge(label, tone)
            if (client.credit.toDoubleOrNull()?.let { it > 0 } == true) {
                Badge("Bakiye ${Format.money(client.credit, client.currency)}", Tone.INFO)
            }
        }
    }
}

@Composable
fun InvoiceRow(invoice: InvoiceRecord, modifier: Modifier = Modifier) {
    val (label, tone) = StatusLabel.invoice(invoice.status)
    RowCard(modifier) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Primary(invoice.number.ifEmpty { "#${invoice.id}" })
            Secondary(invoice.client.ifEmpty { "—" })
            Secondary("Vade ${Format.date(invoice.dueDate)}")
        }
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                Format.money(invoice.total, invoice.currency),
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
            )
            Badge(label, tone)
        }
    }
}
