package org.lifevault.app.core.media

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.sync.withPermit

data class MediaUrlKey(val accountId:Long,val mediaId:Long,val usage:String,val version:String)
data class SignedMediaUrl(val url:String,val expiresAtMs:Long)
class MediaUrlCache(private val now:()->Long=System::currentTimeMillis) {
    private val guard=Any()
    private val entries=LinkedHashMap<MediaUrlKey,SignedMediaUrl>(32,.75f,true)
    private val locks=Array(16) {Mutex()}
    private val requests=Semaphore(4)
    private var closed=false
    suspend fun get(key:MediaUrlKey,fetch:suspend ()->SignedMediaUrl):SignedMediaUrl =
        locks[(key.hashCode() and Int.MAX_VALUE)%locks.size].withLock {
            val cached=synchronized(guard) {check(!closed);entries[key]?.takeIf {it.expiresAtMs>now()+30_000}}
            if(cached!=null) cached else {
                val signed=requests.withPermit {fetch()}
                require(signed.expiresAtMs>now()) {"影像访问地址已过期"}
                synchronized(guard) {
                    check(!closed)
                    entries[key]=signed
                    while(entries.size>256) entries.remove(entries.keys.first())
                }
                signed
            }
        }
    fun invalidate(key:MediaUrlKey) {synchronized(guard) {entries.remove(key)}}
    fun close() {synchronized(guard) {closed=true;entries.clear()}}
}
class MediaRetryBudget {
    private var used=false
    @Synchronized fun renew():Boolean = if(used) false else {used=true;true}
}
