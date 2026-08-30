package com.yazilimbilgini.smartcp

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.lifecycle.viewmodel.compose.viewModel
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.ui.AppScaffold
import com.yazilimbilgini.smartcp.ui.screens.LoginScreen
import com.yazilimbilgini.smartcp.ui.theme.SmartCPTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            SmartCPTheme {
                val session: Session = viewModel(factory = Session.Factory(this))
                // The stored connection decides which half of the app is shown;
                // signing out drops straight back to the login form.
                if (session.isSignedIn) AppScaffold(session) else LoginScreen(session)
            }
        }
    }
}
