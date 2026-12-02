package org.lifevault.app.feature.viewer

fun clampPhotoPan(value:Float,viewport:Float,fitted:Float,scale:Float):Float {
    val limit=((fitted*scale-viewport)/2f).coerceAtLeast(0f)
    return value.coerceIn(-limit,limit)
}
fun remainingSelection(selected:Set<Long>,confirmedDeleted:Set<Long>):Set<Long> = selected-confirmedDeleted
