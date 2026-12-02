package org.lifevault.app.feature.events

import org.junit.Assert.*
import org.junit.Test

class NoteEditingTest {
    @Test fun repeatedListActionContinuesNumberingInSameList() {
        val first=NoteCodec.append(NoteCodec.decode("").document!!,"orderedList")
        val second=NoteCodec.append(first,"orderedList")
        assertEquals(listOf("1. 正文","2. 正文"),NoteCodec.blocks(second).map {it.label})
    }
    private fun sample()=NoteCodec.decode("""{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"ab"},{"type":"text","text":"CD","marks":[{"type":"bold"}]}]}]}""").document!!
    @Test fun insertionPreservesBoldOnUnchangedSuffix() {
        val changed=NoteCodec.editBlock(sample(),listOf(0),"axbCD")
        val block=NoteCodec.blocks(changed).single()
        assertEquals("axbCD",block.text)
        assertEquals(listOf(false,false,false,true,true),block.bold)
    }
    @Test fun selectingMixedTextCanAddAndRemoveBoldWithoutChangingText() {
        val changed=NoteCodec.toggleBold(sample(),listOf(0),1,4)
        assertEquals(listOf(false,true,true,true),NoteCodec.blocks(changed).single().bold)
        val reverted=NoteCodec.toggleBold(changed,listOf(0),1,4)
        assertEquals(listOf(false,false,false,false),NoteCodec.blocks(reverted).single().bold)
        assertEquals("abCD",NoteCodec.blocks(reverted).single().text)
    }
    @Test fun allToolbarBlockKindsRoundTripAndRemainEditable() {
        var doc=NoteCodec.decode("").document!!
        listOf("paragraph","h1","h2","bulletList","orderedList","blockquote").forEach {doc=NoteCodec.append(doc,it)}
        assertEquals(6,NoteCodec.blocks(doc).size)
        NoteCodec.blocks(doc).forEach {doc=NoteCodec.editBlock(doc,it.path,"旅程")}
        assertNotNull(NoteCodec.decode(NoteCodec.encode(doc)).document)
        assertTrue(NoteCodec.blocks(doc).all {it.text=="旅程"})
    }
    @Test fun clearingParagraphDoesNotEmitInvalidEmptyTextNode() {
        val cleared=NoteCodec.editBlock(sample(),listOf(0),"")
        assertEquals("",NoteCodec.blocks(cleared).single().text)
        assertFalse(cleared.json.contains("\"text\":\"\""))
    }
}
