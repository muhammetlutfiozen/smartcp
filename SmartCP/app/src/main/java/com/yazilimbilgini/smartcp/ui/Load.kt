package com.yazilimbilgini.smartcp.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yazilimbilgini.smartcp.core.ApiException

/** The three states any remote screen can be in. */
sealed interface Loadable<out T> {
    data object Loading : Loadable<Nothing>
    data class Ready<T>(val value: T) : Loadable<T>
    data class Failed(val message: String) : Loadable<Nothing>
}

/**
 * Holds one fetch and its retry. Screens get a value plus a `reload()` they can
 * hang a pull-to-refresh or a retry button on.
 */
class Loader<T> internal constructor() {
    var state by mutableStateOf<Loadable<T>>(Loadable.Loading)
        internal set
    var refreshing by mutableStateOf(false)
        internal set
    internal var generation by mutableIntStateOf(0)

    fun reload() {
        generation++
    }
}

/**
 * Runs [fetch] when the screen appears and again on every [Loader.reload]. A
 * reload keeps the previous data on screen so the list does not blink back to a
 * spinner while it refreshes.
 */
@Composable
fun <T> rememberLoader(vararg keys: Any?, fetch: suspend () -> T): Loader<T> {
    val loader = remember(*keys) { Loader<T>() }
    LaunchedEffect(loader, loader.generation) {
        if (loader.state is Loadable.Ready) loader.refreshing = true
        try {
            loader.state = Loadable.Ready(fetch())
        } catch (error: ApiException) {
            // Keep whatever is already on screen; only a first failure blanks it.
            if (loader.state !is Loadable.Ready) {
                loader.state = Loadable.Failed(error.message)
            }
        } catch (error: Exception) {
            if (loader.state !is Loadable.Ready) {
                loader.state = Loadable.Failed(error.message ?: "Veri alınamadı.")
            }
        } finally {
            loader.refreshing = false
        }
    }
    return loader
}

@Composable
fun <T> LoadableContent(
    loader: Loader<T>,
    modifier: Modifier = Modifier,
    content: @Composable (T) -> Unit,
) {
    when (val state = loader.state) {
        is Loadable.Loading -> Box(
            modifier = modifier.fillMaxWidth().padding(48.dp),
            contentAlignment = Alignment.Center,
        ) { CircularProgressIndicator() }

        is Loadable.Failed -> LoadFailure(state.message, loader::reload, modifier)
        is Loadable.Ready -> content(state.value)
    }
}
