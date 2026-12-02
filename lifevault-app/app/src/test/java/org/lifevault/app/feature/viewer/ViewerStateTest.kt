package org.lifevault.app.feature.viewer

import org.lifevault.app.core.model.Media
import org.junit.Assert.*
import org.junit.Test

class ViewerStateTest {
    private fun media(id:Long,video:Boolean)=Media(id,1,if(video) "video" else "image","ready","x",1,"")
    @Test fun videosNeverAutoplayAndSwitchingOrBackgroundStopsPlayback() {
        val viewer=ViewerState();viewer.open(media(1,true));assertFalse(viewer.state.value.playing)
        viewer.play();assertTrue(viewer.state.value.playing)
        viewer.open(media(2,true));assertFalse(viewer.state.value.playing)
        viewer.play();viewer.stop();assertFalse(viewer.state.value.playing)
        viewer.open(media(3,false));viewer.play();assertFalse(viewer.state.value.playing)
        viewer.close();assertNull(viewer.state.value.id)
    }
    @Test fun zoomPreventsSwipeAndResetsForNextImage() {
        val viewer=ViewerState();viewer.open(media(1,false));viewer.zoom(2f);assertFalse(viewer.state.value.canSwipe)
        viewer.zoom(1f);assertTrue(viewer.state.value.canSwipe)
        viewer.zoom(4f);viewer.open(media(2,false));assertEquals(1f,viewer.state.value.scale)
    }
    @Test fun lastLoadedItemNeverWrapsWhenThereMayBeAnotherPage() {
        assertEquals(1,nextMediaIndex(0,2,true));assertNull(nextMediaIndex(1,2,true))
        assertNull(nextMediaIndex(1,2,false));assertNull(nextMediaIndex(0,0,false))
    }
}
