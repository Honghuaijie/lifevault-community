package org.lifevault.app.core.model

data class Account(val id: Long, val username: String)
data class EventCover(val eventId: Long, val latestMediaId: Long, val latestUploadedAt: String,
    val latestProcessingStatus: String, val displayMediaId: Long, val displayMediaType: String, val displayUsage: String)
fun mosaicCovers(covers: List<EventCover>): List<EventCover> = covers.distinctBy { it.eventId }.let {
    it.take(when { it.size >= 4 -> 4; it.size >= 2 -> 2; else -> it.size })
}
data class Plan(val id: Long, val name: String, val description: String, val eventCount: Int, val covers: List<EventCover> = emptyList())
data class Event(val id: Long, val planId: Long, val name: String, val eventDate: String, val location: String, val noteJson: String,
    val cover: EventCover? = null,val coverMediaId:Long = 0)
data class Media(val id: Long, val eventId: Long, val mediaType: String, val processingStatus: String, val originalName: String, val sizeBytes: Long, val createdAt: String,
    val mimeType:String="",val updatedAt:String="",val processedAt:String="",val uploadStatus:String="uploaded") {
    val resourceVersion:String get()="$updatedAt|$processedAt|$processingStatus"
    val thumbnailUsage:String get()=if(mediaType=="video") "cover" else "thumbnail"
}
data class Page<T>(val items: List<T>, val total: Int, val nextPageToken: String?)
