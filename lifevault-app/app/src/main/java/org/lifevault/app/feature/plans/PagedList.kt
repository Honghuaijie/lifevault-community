package org.lifevault.app.feature.plans

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.sync.Mutex
import org.lifevault.app.core.model.Page

data class PageState<T>(val items: List<T> = emptyList(), val total: Int = 0, val loading: Boolean = false,
    val error: Boolean = false, val loaded: Boolean = false, val next: String? = null, val refreshVersion:Int = 0)
class PagedList<T>(private val id: (T) -> Long, private val fetch: suspend (String?) -> Page<T>) {
    private val mutable = MutableStateFlow(PageState<T>())
    val state = mutable.asStateFlow()
    private val mutex = Mutex()
    private var failedRefresh = false
    suspend fun retry() { if (failedRefresh) refresh() else loadNext() }
    suspend fun loadNext() {
        if (!mutex.tryLock()) return
        val before=mutable.value
        try {
            if (before.loaded && before.next==null) return
            mutable.value=before.copy(loading=true,error=false)
            val page=fetch(before.next)
            mutable.value=PageState(items=(before.items+page.items).distinctBy(id),total=page.total,loaded=true,
                next=page.nextPageToken?.takeIf { it.isNotBlank() && it!=before.next },refreshVersion=before.refreshVersion)
            failedRefresh=false
        } catch(e:CancellationException) {mutable.value=before;throw e}
        catch(_:Exception) {failedRefresh=false;mutable.value=before.copy(loading=false,error=true)}
        finally {mutex.unlock()}
    }
    suspend fun refresh() {
        // Mutation-triggered refresh must run after any page request already in flight.
        mutex.lock()
        val before=mutable.value
        try {
            mutable.value=before.copy(loading=true,error=false)
            val page=fetch(null)
            mutable.value=PageState(items=page.items.distinctBy(id),total=page.total,loaded=true,next=page.nextPageToken?.takeIf {it.isNotBlank()},refreshVersion=before.refreshVersion+1)
            failedRefresh=false
        } catch(e:CancellationException) {mutable.value=before;throw e}
        catch(_:Exception) {failedRefresh=true;mutable.value=before.copy(loading=false,error=true)}
        finally {mutex.unlock()}
    }
}
