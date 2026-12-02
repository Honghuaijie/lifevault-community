package org.lifevault.app.feature.trash

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

data class TrashState(val snapshot: TrashSnapshot? = null, val busy: Boolean = false,
    val error: String? = null, val message: String? = null, val stale: Boolean = false)
class TrashViewModel(private val repository: TrashRepository) {
    private val mutable = MutableStateFlow(TrashState())
    val state = mutable.asStateFlow()
    private val mutex = kotlinx.coroutines.sync.Mutex()
    suspend fun refresh() {
        if (!mutex.tryLock()) return
        try { reload() } finally { mutex.unlock() }
    }
    private suspend fun reload() {
        mutable.value = mutable.value.copy(busy = true, error = null)
        try {
            mutable.value = mutable.value.copy(snapshot = repository.load(),busy = false,stale = false)
        } catch (e: kotlinx.coroutines.CancellationException) {
            mutable.value = mutable.value.copy(busy = false,stale = true)
            throw e
        } catch (_: Exception) {
            mutable.value = mutable.value.copy(busy = false,stale = true,error = "回收站加载失败，请刷新重试；当前内容可能不是最新状态。")
        }
    }
    suspend fun restore(item: DeletedEvent): Boolean = mutate("事件已恢复") { repository.restoreEvent(item.event.id) }
    suspend fun restore(item: DeletedMedia): Boolean = mutate("影像已恢复") {
        repository.restoreMedia(item, requireNotNull(mutable.value.snapshot))
    }
    suspend fun delete(event: Boolean, id: Long): Boolean = mutate(if(event) "事件已永久删除" else "影像已永久删除") {
        repository.permanentlyDelete(event,id)
    }
    private suspend fun mutate(message: String, action: suspend () -> Unit): Boolean {
        if (!mutex.tryLock()) return false
        try {
            if (mutable.value.stale || mutable.value.snapshot == null) return false
            mutable.value = mutable.value.copy(busy = true,error = null,message = null)
            try { action() }
            catch (e: kotlinx.coroutines.CancellationException) {
                mutable.value = mutable.value.copy(busy = false,stale = true)
                throw e
            } catch (e: Exception) {
                mutable.value = mutable.value.copy(busy = false,error =
                    org.lifevault.app.core.design.actionError(e,"操作失败，请刷新确认当前状态后重试"))
                return false
            }
            mutable.value = mutable.value.copy(message = message)
            // 操作已经成功，后续刷新失败只标为内容过期，不能诱导重复提交操作。
            reload()
            return true
        } finally { mutex.unlock() }
    }
}
