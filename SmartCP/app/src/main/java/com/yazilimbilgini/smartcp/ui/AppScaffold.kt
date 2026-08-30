package com.yazilimbilgini.smartcp.ui

import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ReceiptLong
import androidx.compose.material.icons.filled.Dashboard
import androidx.compose.material.icons.filled.Group
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.ShoppingCart
import androidx.compose.material.icons.filled.SupportAgent
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import androidx.navigation.NavType
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.ui.screens.ClientsScreen
import com.yazilimbilgini.smartcp.ui.screens.DashboardScreen
import com.yazilimbilgini.smartcp.ui.screens.InvoicesScreen
import com.yazilimbilgini.smartcp.ui.screens.OrderDetailScreen
import com.yazilimbilgini.smartcp.ui.screens.OrdersScreen
import com.yazilimbilgini.smartcp.ui.screens.SettingsScreen
import com.yazilimbilgini.smartcp.ui.screens.TicketDetailScreen
import com.yazilimbilgini.smartcp.ui.screens.TicketsScreen

private data class Tab(val route: String, val label: String, val icon: ImageVector)

private val TABS = listOf(
    Tab("dashboard", "Panel", Icons.Filled.Dashboard),
    Tab("orders", "Siparişler", Icons.Filled.ShoppingCart),
    Tab("tickets", "Destek", Icons.Filled.SupportAgent),
    Tab("clients", "Müşteriler", Icons.Filled.Group),
    Tab("settings", "Ayarlar", Icons.Filled.Settings),
)

private val TITLES = mapOf(
    "dashboard" to "Panel",
    "orders" to "Siparişler",
    "tickets" to "Destek talepleri",
    "clients" to "Müşteriler",
    "invoices" to "Faturalar",
    "settings" to "Ayarlar",
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AppScaffold(session: Session) {
    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val route = entry?.destination?.route.orEmpty()
    val onTab = TABS.any { it.route == route }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        TITLES[route] ?: when {
                            route.startsWith("ticket/") -> "Talep"
                            route.startsWith("order/") -> "Sipariş"
                            else -> "Smart CP"
                        },
                        fontWeight = FontWeight.SemiBold,
                    )
                },
                navigationIcon = {
                    if (!onTab) {
                        IconButton(onClick = { nav.popBackStack() }) {
                            Icon(
                                Icons.AutoMirrored.Filled.ArrowBack,
                                contentDescription = "Geri",
                            )
                        }
                    }
                },
                actions = {
                    if (route == "dashboard") {
                        IconButton(onClick = { nav.navigate("invoices") }) {
                            Icon(
                                Icons.AutoMirrored.Filled.ReceiptLong,
                                contentDescription = "Faturalar",
                            )
                        }
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface,
                ),
            )
        },
        bottomBar = {
            if (onTab) {
                NavigationBar(containerColor = MaterialTheme.colorScheme.surface) {
                    TABS.forEach { tab ->
                        NavigationBarItem(
                            selected = route == tab.route,
                            onClick = {
                                if (route != tab.route) {
                                    nav.navigate(tab.route) {
                                        // Tabs switch rather than stack, and each
                                        // keeps its own scroll and search state.
                                        popUpTo(nav.graph.findStartDestination().id) {
                                            saveState = true
                                        }
                                        launchSingleTop = true
                                        restoreState = true
                                    }
                                }
                            },
                            icon = { Icon(tab.icon, contentDescription = null) },
                            label = { Text(tab.label) },
                        )
                    }
                }
            }
        },
    ) { padding ->
        NavHost(
            navController = nav,
            startDestination = "dashboard",
            modifier = Modifier.fillMaxSize().padding(padding),
        ) {
            composable("dashboard") {
                DashboardScreen(
                    session,
                    onOpenOrder = { nav.navigate("order/$it") },
                    onOpenTicket = { nav.navigate("ticket/$it") },
                )
            }
            composable("orders") { OrdersScreen(session) { nav.navigate("order/$it") } }
            composable("tickets") { TicketsScreen(session) { nav.navigate("ticket/$it") } }
            composable("clients") { ClientsScreen(session) }
            composable("invoices") { InvoicesScreen(session) }
            composable("settings") { SettingsScreen(session) }
            composable(
                "order/{id}",
                arguments = listOf(navArgument("id") { type = NavType.IntType }),
            ) { backStack ->
                OrderDetailScreen(session, backStack.arguments?.getInt("id") ?: 0)
            }
            composable(
                "ticket/{id}",
                arguments = listOf(navArgument("id") { type = NavType.IntType }),
            ) { backStack ->
                TicketDetailScreen(session, backStack.arguments?.getInt("id") ?: 0)
            }
        }
    }
}
