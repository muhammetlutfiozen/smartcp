package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.ui.SectionCard
import com.yazilimbilgini.smartcp.ui.SectionTitle

@Composable
fun SettingsScreen(session: Session) {
    var confirming by remember { mutableStateOf(false) }
    val actor = session.actor
    val credentials = session.credentials

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        SectionCard {
            SectionTitle("Bağlantı")
            Field("Sunucu", session.siteHost)
            Field(
                "Kimlik doğrulama",
                if (credentials?.usesApiToken == true) "API token" else "Personel oturumu",
            )
        }

        SectionCard {
            SectionTitle("Hesap")
            Field("Ad", actor?.name ?: "—")
            Field("E-posta", actor?.email ?: "—")
            Field(
                "Yetki",
                when {
                    actor == null -> "—"
                    actor.isSuper -> "Tam yetki"
                    else -> "${actor.permissions.size} izin"
                },
            )
        }

        SectionCard {
            SectionTitle("Uygulama")
            Field("Sürüm", "1.0")
            Text(
                "Giriş bilgileri yalnızca bu cihazda, uygulamaya özel alanda saklanır ve " +
                    "yedeklemeye dahil edilmez.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        OutlinedButton(
            onClick = { confirming = true },
            shape = RoundedCornerShape(12.dp),
            modifier = Modifier.fillMaxWidth(),
        ) { Text("Çıkış yap") }
    }

    if (confirming) {
        AlertDialog(
            onDismissRequest = { confirming = false },
            title = { Text("Çıkış yapılsın mı?") },
            text = { Text("Kayıtlı giriş bilgileri bu cihazdan silinir.") },
            confirmButton = {
                TextButton(onClick = {
                    confirming = false
                    session.signOut()
                }) { Text("Çıkış yap") }
            },
            dismissButton = {
                TextButton(onClick = { confirming = false }) { Text("Vazgeç") }
            },
        )
    }
}

@Composable
private fun Field(label: String, value: String) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            label,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(value, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
    }
}
