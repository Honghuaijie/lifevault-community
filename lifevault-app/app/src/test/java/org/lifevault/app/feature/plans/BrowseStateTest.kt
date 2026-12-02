package org.lifevault.app.feature.plans

import org.junit.Assert.*
import org.junit.Test

class BrowseStateTest {
    @Test fun eventNavigationCarriesIdsAndBackRestoresSeparateAnchors() {
        val state=BrowseState()
        state.saveAnchor("plans",8,25)
        state.openPlan(7)
        state.saveAnchor("events:7",12,35)
        state.openEvent(7,99)
        assertEquals("event:7:99",state.route.value)
        val restored=BrowseState.restore(state.save())
        assertEquals("event:7:99",restored.route.value)
        assertTrue(restored.back())
        assertEquals("events:7",restored.route.value)
        assertEquals(ScrollAnchor(12,35),restored.anchor(restored.route.value))
        restored.openPlan(9)
        assertEquals(ScrollAnchor(),restored.anchor(restored.route.value))
        restored.back()
        assertEquals(ScrollAnchor(8,25),restored.anchor("plans"))
    }
    @Test fun uploadReturnsToItsActualOrigin() {
        val state=BrowseState()
        state.go("mine"); state.go("uploads")
        state.back()
        assertEquals("mine",state.route.value)
        state.openEvent(7,99);state.go("uploads")
        assertEquals(7L to 99L,state.uploadTarget())
        state.back()
        assertEquals("event:7:99",state.route.value)
    }
    @Test fun accountAndTrashRestoreAndReturnToMine() {
        for (route in listOf("account","trash")) {
            val state=BrowseState();state.go("mine");state.go(route)
            val restored=BrowseState.restore(state.save())
            assertEquals(route,restored.route.value)
            restored.back();assertEquals("mine",restored.route.value)
        }
    }

}
