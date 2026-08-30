package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.runtime.Composable
import com.yazilimbilgini.smartcp.core.ClientRow as ClientRecord
import com.yazilimbilgini.smartcp.core.InvoiceRow as InvoiceRecord
import com.yazilimbilgini.smartcp.core.OrderSummary
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.core.TicketSummary

@Composable
fun OrdersScreen(session: Session, onOpen: (Int) -> Unit) {
    PagedList(
        session = session,
        path = "admin/orders",
        searchHint = "Sipariş no veya müşteri ara",
        emptyText = "Sipariş bulunamadı.",
        parse = OrderSummary::from,
        itemKey = { it.id },
        onSelect = { onOpen(it.id) },
    ) { OrderRow(it) }
}

@Composable
fun TicketsScreen(session: Session, onOpen: (Int) -> Unit) {
    PagedList(
        session = session,
        path = "admin/tickets",
        searchHint = "Konu veya talep no ara",
        emptyText = "Talep bulunamadı.",
        parse = TicketSummary::from,
        itemKey = { it.id },
        onSelect = { onOpen(it.id) },
    ) { TicketRow(it) }
}

@Composable
fun ClientsScreen(session: Session) {
    PagedList(
        session = session,
        path = "admin/clients",
        searchHint = "Ad, e-posta veya müşteri no ara",
        emptyText = "Müşteri bulunamadı.",
        parse = ClientRecord::from,
        itemKey = { it.id },
    ) { ClientRow(it) }
}

@Composable
fun InvoicesScreen(session: Session) {
    PagedList(
        session = session,
        path = "admin/invoices",
        searchHint = "Fatura no veya müşteri ara",
        emptyText = "Fatura bulunamadı.",
        parse = InvoiceRecord::from,
        itemKey = { it.id },
    ) { InvoiceRow(it) }
}
