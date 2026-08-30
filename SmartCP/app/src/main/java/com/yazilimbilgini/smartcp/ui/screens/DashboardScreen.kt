package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ReceiptLong
import androidx.compose.material.icons.filled.Cloud
import androidx.compose.material.icons.filled.Group
import androidx.compose.material.icons.filled.Payments
import androidx.compose.material.icons.filled.ShoppingCart
import androidx.compose.material.icons.filled.SupportAgent
import androidx.compose.material.icons.filled.TrendingUp
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yazilimbilgini.smartcp.core.Dashboard
import com.yazilimbilgini.smartcp.core.Format
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.core.Tone
import com.yazilimbilgini.smartcp.ui.EmptyHint
import com.yazilimbilgini.smartcp.ui.LoadableContent
import com.yazilimbilgini.smartcp.ui.SectionCard
import com.yazilimbilgini.smartcp.ui.SectionTitle
import com.yazilimbilgini.smartcp.ui.StatTile
import com.yazilimbilgini.smartcp.ui.rememberLoader

@Composable
fun DashboardScreen(
    session: Session,
    onOpenOrder: (Int) -> Unit,
    onOpenTicket: (Int) -> Unit,
) {
    val loader = rememberLoader { Dashboard.from(session.api.getObject("admin/dashboard")) }

    LoadableContent(loader, Modifier.fillMaxSize()) { data ->
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                Column {
                    Text(
                        "Merhaba, ${session.actor?.name ?: "yönetici"}",
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        session.siteHost,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            item {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    StatTile(
                        "Bugünkü tahsilat",
                        Format.money(data.incomeToday, data.currency),
                        Icons.Filled.Payments,
                        Modifier.weight(1f),
                        Tone.SUCCESS,
                    )
                    StatTile(
                        "Bu ay",
                        Format.money(data.incomeMonth, data.currency),
                        Icons.Filled.TrendingUp,
                        Modifier.weight(1f),
                        Tone.INFO,
                    )
                }
            }
            item {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    StatTile(
                        "Aylık yinelenen",
                        Format.money(data.mrr, data.currency),
                        Icons.AutoMirrored.Filled.ReceiptLong,
                        Modifier.weight(1f),
                        Tone.INFO,
                    )
                    StatTile(
                        "Gecikmiş",
                        Format.money(data.overdue, data.currency),
                        Icons.Filled.Warning,
                        Modifier.weight(1f),
                        if (data.overdue.toDoubleOrNull()?.let { it > 0 } == true) Tone.DANGER
                        else Tone.NEUTRAL,
                    )
                }
            }

            item {
                SectionCard {
                    SectionTitle("Özet")
                    CountRow("Müşteriler", data.clients, Icons.Filled.Group)
                    CountRow("Aktif hizmetler", data.activeServices, Icons.Filled.Cloud)
                    CountRow("Alan adları", data.domains, Icons.Filled.Cloud)
                    CountRow("Bekleyen sipariş", data.pendingOrders, Icons.Filled.ShoppingCart)
                    CountRow("Açık talep", data.openTickets, Icons.Filled.SupportAgent)
                    CountRow(
                        "Gecikmiş fatura",
                        data.overdueInvoices,
                        Icons.AutoMirrored.Filled.ReceiptLong,
                    )
                    if (data.serversDown > 0) {
                        CountRow("Erişilemeyen sunucu", data.serversDown, Icons.Filled.Warning)
                    }
                }
            }

            item {
                SectionCard {
                    SectionTitle("Son siparişler")
                    if (data.recentOrders.isEmpty()) {
                        EmptyHint("Henüz sipariş yok.")
                    }
                }
            }
            items(data.recentOrders, key = { "order-${it.id}" }) { order ->
                OrderRow(order, Modifier.clickable { onOpenOrder(order.id) })
            }

            item {
                SectionCard {
                    SectionTitle("Son talepler")
                    if (data.recentTickets.isEmpty()) {
                        EmptyHint("Açık talep yok.")
                    }
                }
            }
            items(data.recentTickets, key = { "ticket-${it.id}" }) { ticket ->
                TicketRow(ticket, Modifier.clickable { onOpenTicket(ticket.id) })
            }
        }
    }
}

@Composable
private fun CountRow(
    label: String,
    value: Int,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
        ) {
            androidx.compose.material3.Icon(
                icon,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(0.dp),
            )
            Text(label, style = MaterialTheme.typography.bodyMedium)
        }
        Text(
            value.toString(),
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.SemiBold,
        )
    }
}
