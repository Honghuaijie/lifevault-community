package org.lifevault.app.feature.viewer

import org.junit.Assert.*
import org.junit.Test

class ViewerMathTest {
    @Test fun fittedImageCannotPanIntoBlankAreaAndZoomedImageStaysBounded() {
        assertEquals(0f,clampPhotoPan(50f,300f,300f,1f))
        assertEquals(0f,clampPhotoPan(50f,600f,200f,2f))
        assertEquals(150f,clampPhotoPan(900f,300f,300f,2f))
        assertEquals(-150f,clampPhotoPan(-900f,300f,300f,2f))
    }
    @Test fun partialDeleteKeepsUnacknowledgedSelectionForRetry() {
        assertEquals(setOf(2L,3L),remainingSelection(setOf(1L,2L,3L),setOf(1L,99L)))
        assertEquals(setOf(1L),remainingSelection(setOf(1L),emptySet()))
    }
}
