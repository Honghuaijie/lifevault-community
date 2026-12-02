package org.lifevault.app.feature.events

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class NoteCodecTest {
    @Test fun structurallyInvalidListsCannotBeEdited() {
        listOf(
            """{"type":"doc","content":[{"type":"orderedList","content":[]}]}""",
            """{"type":"doc","content":[{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"heading","attrs":{"level":1}}]}]}]}"""
        ).forEach {assertNull(NoteCodec.decode(it).document)}
    }
    @Test fun futureInlineAttributesAndTrailingGarbageAreNotSilentlyDiscarded() {
        listOf(
            """{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x","attrs":{"color":"red"}}]}]}""",
            """{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x","marks":[{"type":"bold","attrs":{"custom":true}}]}]}]}""",
            """{"type":"doc","content":[]} trailing"""
        ).forEach {assertNull(NoteCodec.decode(it).document)}
    }
    private val nested="""{"type":"doc","content":[{"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"旅程","marks":[{"type":"bold"}]}]},{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"风景"}]},{"type":"blockquote","content":[{"type":"blockquote","content":[{"type":"orderedList","attrs":{"start":3},"content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"晴天"}]}]}]}]}]},{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"山路"}]}]}]}]}"""
    @Test fun webHeadingsBoldListsAndNestedQuotesRoundTripExactly() {
        val parsed=NoteCodec.decode(nested)
        assertNull(parsed.problem)
        assertEquals(nested,NoteCodec.encode(parsed.document!!))
    }
    @Test fun changingOneTextKeepsSiblingFormattingAndNestedStructure() {
        val edited=NoteCodec.replaceText(NoteCodec.decode(nested).document!!,listOf(0,0),"新的旅程")
        val json=JSONObject(NoteCodec.encode(edited))
        assertEquals("新的旅程",json.getJSONArray("content").getJSONObject(0).getJSONArray("content").getJSONObject(0).getString("text"))
        assertEquals("bold",json.getJSONArray("content").getJSONObject(0).getJSONArray("content").getJSONObject(0).getJSONArray("marks").getJSONObject(0).getString("type"))
        assertEquals(JSONObject(nested).getJSONArray("content").getJSONObject(2).toString(),json.getJSONArray("content").getJSONObject(2).toString())
        assertEquals(nested,NoteCodec.encode(NoteCodec.decode(nested).document!!))
    }
    @Test fun unknownNodesMarksAndDamagedJsonCannotBecomeEmptyEditableNotes() {
        listOf("broken","[]","{}","""{"type":"doc","content":[{"type":"image","attrs":{"src":"private"}}]}""",
            """{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x","marks":[{"type":"link"}]}]}]}""",
            """{"type":"doc","content":[{"type":"text","text":"invalid root child"}]}""").forEach {
            val parsed=NoteCodec.decode(it)
            assertNull(parsed.document)
            assertNotNull(parsed.problem)
        }
    }
    @Test fun blankNoteCanBeEditedAndInvalidTextPathIsRejected() {
        assertNotNull(NoteCodec.decode("").document)
        assertThrows(IllegalArgumentException::class.java) {NoteCodec.replaceText(NoteCodec.decode(nested).document!!,listOf(0),"bad")}
    }
}
