package com.yazilimbilgini.smartcp.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import com.yazilimbilgini.smartcp.core.ApiException
import com.yazilimbilgini.smartcp.core.Session
import com.yazilimbilgini.smartcp.core.map
import com.yazilimbilgini.smartcp.ui.EmptyHint
import com.yazilimbilgini.smartcp.ui.LoadFailure
import kotlinx.coroutines.delay
import org.json.JSONObject

private const val PAGE_SIZE = 25

/**
 * The list screens differ only in their endpoint and their row, so they share
 * one implementation: search, paging and the empty/failed states are written
 * once.
 */
@Composable
fun <T> PagedList(
    session: Session,
    path: String,
    searchHint: String,
    emptyText: String,
    parse: (JSONObject) -> T,
    itemKey: (T) -> Any,
    onSelect: ((T) -> Unit)? = null,
    query: Map<String, String> = emptyMap(),
    row: @Composable (T) -> Unit,
) {
    var search by remember { mutableStateOf("") }
    var applied by remember { mutableStateOf("") }
    val rows = remember { mutableStateListOf<T>() }
    var page by remember { mutableIntStateOf(1) }
    var loading by remember { mutableStateOf(true) }
    var exhausted by remember { mutableStateOf(false) }
    var failure by remember { mutableStateOf<String?>(null) }
    var attempt by remember { mutableIntStateOf(0) }

    // Typing should not fire a request per keystroke.
    LaunchedEffect(search) {
        if (search != applied) {
            delay(350)
            applied = search
        }
    }

    LaunchedEffect(applied, attempt) {
        loading = true
        failure = null
        page = 1
        exhausted = false
        try {
            val parameters = buildMap {
                putAll(query)
                put("page", "1")
                put("per_page", PAGE_SIZE.toString())
                if (applied.isNotBlank()) put("search", applied.trim())
            }
            val fetched = session.api.getArray(path, parameters).map(parse)
            rows.clear()
            rows.addAll(fetched)
            exhausted = fetched.size < PAGE_SIZE
        } catch (error: ApiException) {
            failure = error.message
        } catch (error: Exception) {
            failure = error.message ?: "Liste alınamadı."
        } finally {
            loading = false
        }
    }

    var loadingMore by remember { mutableStateOf(false) }
    suspend fun loadMore() {
        if (loadingMore || exhausted) return
        loadingMore = true
        try {
            val next = page + 1
            val parameters = buildMap {
                putAll(query)
                put("page", next.toString())
                put("per_page", PAGE_SIZE.toString())
                if (applied.isNotBlank()) put("search", applied.trim())
            }
            val fetched = session.api.getArray(path, parameters).map(parse)
            rows.addAll(fetched)
            page = next
            exhausted = fetched.size < PAGE_SIZE
        } catch (_: Exception) {
            // A failed "load more" leaves the rows already on screen alone; the
            // button stays available for another try.
            exhausted = false
        } finally {
            loadingMore = false
        }
    }

    var wantsMore by remember { mutableIntStateOf(0) }
    LaunchedEffect(wantsMore) { if (wantsMore > 0) loadMore() }

    Column(Modifier.fillMaxSize()) {
        OutlinedTextField(
            value = search,
            onValueChange = { search = it },
            placeholder = { Text(searchHint) },
            leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
            trailingIcon = {
                if (search.isNotEmpty()) {
                    IconButton(onClick = { search = "" }) {
                        Icon(Icons.Filled.Close, contentDescription = "Aramayı temizle")
                    }
                }
            },
            singleLine = true,
            shape = RoundedCornerShape(12.dp),
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 8.dp),
        )

        when {
            failure != null -> LoadFailure(failure!!, { attempt++ })

            loading && rows.isEmpty() -> Box(
                modifier = Modifier.fillMaxSize(),
                contentAlignment = Alignment.Center,
            ) { CircularProgressIndicator() }

            rows.isEmpty() -> EmptyHint(emptyText)

            else -> LazyColumn(
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                items(rows.toList(), key = { itemKey(it) }) { item ->
                    val modifier = if (onSelect != null) {
                        Modifier.clickable { onSelect(item) }
                    } else {
                        Modifier
                    }
                    Box(modifier) { row(item) }
                }
                if (!exhausted) {
                    item {
                        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                            if (loadingMore) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(22.dp),
                                    strokeWidth = 2.dp,
                                )
                            } else {
                                TextButton(onClick = { wantsMore++ }) { Text("Daha fazla yükle") }
                            }
                        }
                    }
                }
                item {
                    Text(
                        "${rows.size} kayıt",
                        modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                }
            }
        }
    }
}
