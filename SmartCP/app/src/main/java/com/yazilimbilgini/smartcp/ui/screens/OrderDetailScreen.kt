package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import com.yazilimbilgini.smartcp.core.OrderDetail
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.core.StatusLabel
import com.yazilimbilgini.smartcp.ui.Badge
import com.yazilimbilgini.smartcp.ui.LoadableContent
import com.yazilimbilgini.smartcp.ui.SectionCard
import com.yazilimbilgini.smartcp.ui.SectionTitle
import com.yazilimbilgini.smartcp.ui.rememberLoader
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable
fun OrderDetailScreen(session: Session, orderId: Int) {
    val loader = rememberLoader(orderId) {
        OrderDetail.from(session.api.getObject("admin/orders/$orderId"))
    }

    LoadableContent(loader, Modifier.fillMaxSize()) { order ->
        val scope = rememberCoroutineScope()
        var working by remember { mutableStateOf(false) }
        var error by remember { mutableStateOf<String?>(null) }
        var pending by remember { mutableStateOf<String?>(null) }

        fun run(action: String) {
            working = true
            error = null
            scope.launch {
                try {
                    val body = JSONObject().put("action", action)
                    // Accepting an order provisions it, exactly as the web panel
                    // does from the same endpoint.
                    if (action == "accept") body.put("provision", true)
                    session.api.post("admin/orders/$orderId/action", body)
                    loader.reload()
                } catch (failure: ApiException) {
                    error = failure.message
                } catch (failure: Exception) {
                    error = failure.message ?: "İşlem tamamlanamadı."
                } finally {
                    working = false
                }
            }
        }

        val (statusLabel, statusTone) = StatusLabel.order(order.status)

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                SectionCard {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            order.number.ifEmpty { "#${order.id}" },
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.Bold,
                        )
                        Badge(statusLabel, statusTone)
                    }
                    DetailRow("Müşteri", order.client.ifEmpty { "—" })
                    DetailRow("Tarih", Format.dateTime(order.date))
                    DetailRow("Tutar", Format.money(order.amount, order.currency))
                    if (order.paymentMethod.isNotEmpty()) {
                        DetailRow("Ödeme yöntemi", order.paymentMethod)
                    }
                    if (order.notes.isNotEmpty()) DetailRow("Not", order.notes)
                }
            }

            item {
                SectionCard {
                    SectionTitle("Kalemler", "${order.items.size} adet")
                }
            }
            items(order.items, key = { it.id }) { line ->
                SectionCard {
                    Text(line.description, style = MaterialTheme.typography.bodyMedium)
                    if (line.domain.isNotEmpty()) {
                        Text(
                            line.domain,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    HorizontalDivider()
                    Text(
                        Format.money(line.amount, order.currency),
                        style = MaterialTheme.typography.bodyMedium,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }

            if (order.status == "pending") {
                item {
                    error?.let {
                        Text(
                            it,
                            color = MaterialTheme.colorScheme.error,
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.padding(bottom = 6.dp),
                        )
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Button(
                            onClick = { pending = "accept" },
                            enabled = !working,
                            shape = RoundedCornerShape(12.dp),
                            modifier = Modifier.weight(1f),
                        ) {
                            if (working) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(18.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.onPrimary,
                                )
                            } else {
                                Text("Onayla")
                            }
                        }
                        OutlinedButton(
                            onClick = { pending = "cancel" },
                            enabled = !working,
                            shape = RoundedCornerShape(12.dp),
                            colors = ButtonDefaults.outlinedButtonColors(
                                contentColor = MaterialTheme.colorScheme.error,
                            ),
                            modifier = Modifier.weight(1f),
                        ) { Text("İptal et") }
                    }
                }
            }
        }

        // Approving provisions real hosting accounts, so it asks first.
        pending?.let { action ->
            AlertDialog(
                onDismissRequest = { pending = null },
                title = {
                    Text(if (action == "accept") "Sipariş onaylansın mı?" else "Sipariş iptal edilsin mi?")
                },
                text = {
                    Text(
                        if (action == "accept") {
                            "Hizmetler kurulacak ve müşteriye bilgilendirme gönderilecek."
                        } else {
                            "Sipariş iptal edilecek ve hizmetler kurulmayacak."
                        }
                    )
                },
                confirmButton = {
                    TextButton(onClick = {
                        pending = null
                        run(action)
                    }) { Text(if (action == "accept") "Onayla" else "İptal et") }
                },
                dismissButton = {
                    TextButton(onClick = { pending = null }) { Text("Vazgeç") }
                },
            )
        }
    }
}

@Composable
private fun DetailRow(label: String, value: String) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            label,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            value,
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.Medium,
        )
    }
}
