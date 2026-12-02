package org.lifevault.app.feature.viewer

import androidx.compose.foundation.gestures.*
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntSize
import coil.ImageLoader
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.Media
import kotlin.math.min

@Composable
fun PhotoPane(media:Media,repository:MediaRepository,loader:ImageLoader,controller:ViewerState,modifier:Modifier) {
    val viewing by controller.state.collectAsState()
    var viewport by remember {mutableStateOf(IntSize.Zero)}
    var intrinsic by remember {mutableStateOf(IntSize.Zero)}
    var offset by remember {mutableStateOf(Offset.Zero)}
    fun transform(scale:Float,pan:Offset,center:Offset) {
        val old=controller.state.value.scale
        val next=scale.coerceIn(1f,5f)
        val ratio=next/old
        val anchor=center-Offset(viewport.width/2f,viewport.height/2f)
        val candidate=(offset-anchor)*ratio+anchor+pan
        val fitted=if(intrinsic.width>0 && intrinsic.height>0) {
            val fit=min(viewport.width.toFloat()/intrinsic.width,viewport.height.toFloat()/intrinsic.height)
            Offset(intrinsic.width*fit,intrinsic.height*fit)
        } else Offset(viewport.width.toFloat(),viewport.height.toFloat())
        offset=Offset(clampPhotoPan(candidate.x,viewport.width.toFloat(),fitted.x,next),clampPhotoPan(candidate.y,viewport.height.toFloat(),fitted.y,next))
        controller.zoom(next)
    }
    val transformLatest by rememberUpdatedState(::transform)
    LaunchedEffect(viewing.scale) {if(viewing.scale<=1f) offset=Offset.Zero}
    Box(modifier.clipToBounds().onSizeChanged {viewport=it}
        .pointerInput(media.id) {
            detectTapGestures(onDoubleTap={position -> transformLatest(if(controller.state.value.scale>1f) 1f else 2.5f,Offset.Zero,position)})
        }.pointerInput(media.id) {
            awaitEachGesture {
                awaitFirstDown(requireUnconsumed=false)
                do {
                    val event=awaitPointerEvent()
                    if(event.changes.any {it.pressed} && (event.changes.count {it.pressed}>=2 || controller.state.value.scale>1.01f)) {
                        transformLatest(controller.state.value.scale*event.calculateZoom(),event.calculatePan(),event.calculateCentroid(useCurrent=true))
                        event.changes.forEach {it.consume()}
                    }
                } while(event.changes.any {it.pressed})
            }
        }) {
        MediaImage(media,"original",repository,loader,Modifier.fillMaxSize().graphicsLayer {
            scaleX=viewing.scale;scaleY=viewing.scale;translationX=offset.x;translationY=offset.y
        },ContentScale.Fit,onDimensions={w,h->intrinsic=IntSize(w,h)})
    }
}
