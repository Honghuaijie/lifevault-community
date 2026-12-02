package org.lifevault.app.feature.uploads

import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.upload.*
import org.junit.Assert.*
import org.junit.Test

class UploadPresentationTest {
    private fun task(state:String)=UploadTaskEntity("one",1,2,state=state,sizeBytes=100,confirmedBytes=50)
    private fun savedTask(id:String,mediaId:Long?,eventId:Long=2)=task("saved").copy(taskId=id,mediaId=mediaId,eventId=eventId)
    @Test fun eightCompletedTasksWithRepeatedMediaCountSevenSavedImages() {
        val tasks=(1L..7L).map {savedTask("task-$it",it)} + savedTask("repeat",7)
        val summary=uploadSummary(tasks,null)
        assertEquals(8,summary.totalTasks)
        assertEquals(8,summary.completedTasks)
        assertEquals(7,summary.savedMedia)
        assertEquals(1,summary.duplicateTasks)
        assertEquals(0,summary.unconfirmedTasks)
        assertEquals(2,sharedSavedMediaTaskCount(tasks[6],tasks))
        assertEquals(2,sharedSavedMediaTaskCount(tasks[7],tasks))
        assertEquals(1,sharedSavedMediaTaskCount(tasks[0],tasks))
    }
    @Test fun eightDistinctCompletedTasksCountEightSavedImages() {
        val tasks=(1L..8L).map {savedTask("task-$it",it)}
        val summary=uploadSummary(tasks,null)
        assertEquals(8,summary.totalTasks)
        assertEquals(8,summary.completedTasks)
        assertEquals(8,summary.savedMedia)
        assertEquals(0,summary.duplicateTasks)
        assertEquals(0,summary.unconfirmedTasks)
    }
    @Test fun sameMediaInDifferentEventsCountsAsSeparateEventImages() {
        val tasks=listOf(savedTask("first",9),savedTask("second",9,3),task("queued").copy(taskId="pending",eventId=3))
        val all=uploadSummary(tasks,null)
        assertEquals(3,all.totalTasks)
        assertEquals(2,all.completedTasks)
        assertEquals(2,all.savedMedia)
        assertEquals(0,all.duplicateTasks)
        val selected=uploadSummary(tasks,2)
        assertEquals(1,selected.totalTasks)
        assertEquals(1,selected.completedTasks)
        assertEquals(1,selected.savedMedia)
        assertEquals(1,sharedSavedMediaTaskCount(tasks[0],tasks))
        assertEquals(1,sharedSavedMediaTaskCount(tasks[1],tasks))
    }
    @Test fun savedTasksWithoutMediaIdsRemainUnconfirmedInsteadOfCountingAsImages() {
        val tasks=listOf(savedTask("known",9),savedTask("unknown-one",null),savedTask("unknown-two",null),
            task("confirming").copy(taskId="pending",mediaId=10))
        val summary=uploadSummary(tasks,null)
        assertEquals(4,summary.totalTasks)
        assertEquals(3,summary.completedTasks)
        assertEquals(1,summary.savedMedia)
        assertEquals(0,summary.duplicateTasks)
        assertEquals(2,summary.unconfirmedTasks)
        assertEquals(0,sharedSavedMediaTaskCount(tasks[1],tasks))
        assertEquals(0,sharedSavedMediaTaskCount(tasks[3],tasks))
    }
    @Test fun savedFileWithFailedCoverAppearsInBothSavedAndAttention() {
        val task=task("saved").copy(processingStatus="failed",mediaId=9)
        assertEquals(listOf(task),filterUploads(listOf(task),UploadFilter.SAVED,null))
        assertEquals(listOf(task),filterUploads(listOf(task),UploadFilter.ATTENTION,null))
        assertEquals(RetryAction.PROCESSING_INFO,retryAction(task))
    }
    @Test fun confirmingIsNotSavedAndEventFilterDoesNotMutateQueue() {
        val tasks=listOf(task("confirming"),task("uploading").copy(taskId="two",eventId=3))
        assertTrue(filterUploads(tasks,UploadFilter.SAVED,null).isEmpty())
        assertEquals(1,filterUploads(tasks,UploadFilter.ACTIVE,2).size)
        assertEquals(2,tasks.size)
        assertEquals(RetryAction.NONE,retryAction(tasks.first()))
    }
    @Test fun retryChoiceDoesNotResendSavedFilesAndUnreadableSourceNeedsReselection() {
        assertEquals(RetryAction.TRANSFER,retryAction(task("waiting_retry")))
        assertEquals(RetryAction.RESELECT,retryAction(task("source_unavailable")))
        assertEquals(RetryAction.SIGN_IN,retryAction(task("paused_auth")))
        assertEquals(RetryAction.NONE,retryAction(task("saved").copy(processingStatus="ready")))
    }
    @Test fun staleLiveProgressCannotOverrideTerminalFailureOrSavedBytes() {
        val live=UploadObservation(UploadPhase.SENDING_PART,bytes=90,total=100)
        assertEquals(50L,uploadedBytes(task("failed"),live))
        assertEquals(100L,uploadedBytes(task("saved"),live))
        assertEquals(90L,uploadedBytes(task("uploading"),live))
    }
}
