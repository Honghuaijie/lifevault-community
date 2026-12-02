package org.lifevault.app.feature.events

import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener

data class NoteDocument(val json:String)
data class NoteParseResult(val document:NoteDocument?,val problem:String?=null)
data class NoteBlock(val path:List<Int>,val label:String,val text:String,val bold:List<Boolean>,val depth:Int)
object NoteCodec {
    fun blocks(document:NoteDocument):List<NoteBlock> = buildList {
        fun visit(value:JSONObject,path:List<Int>,depth:Int,prefix:String) {
            val type=value.getString("type")
            val children=value.optJSONArray("content")?:JSONArray()
            if(type=="paragraph" || type=="heading") {
                val text=StringBuilder();val flags=mutableListOf<Boolean>()
                for(i in 0 until children.length()) {
                    val run=children.getJSONObject(i);val part=run.getString("text")
                    text.append(part);repeat(part.length) {flags+=(run.optJSONArray("marks")?.length()?:0)>0}
                }
                add(NoteBlock(path,prefix+if(type=="heading") "H${value.getJSONObject("attrs").getInt("level")}" else "正文",text.toString(),flags,depth))
            } else for(i in 0 until children.length()) {
                val nextPrefix=when(type) {
                    "bulletList" -> "• "
                    "orderedList" -> "${(value.optJSONObject("attrs")?.optInt("start",1)?:1)+i}. "
                    "blockquote" -> "$prefix 引用 · "
                    else -> prefix
                }
                visit(children.getJSONObject(i),path+i,depth+if(type in setOf("blockquote","listItem")) 1 else 0,nextPrefix)
            }
        }
        visit(JSONObject(encode(document)),emptyList(),0,"")
    }
    fun editBlock(document:NoteDocument,path:List<Int>,text:String):NoteDocument {
        val before=blocks(document).first {it.path==path}
        var prefix=0
        while(prefix<minOf(before.text.length,text.length) && before.text[prefix]==text[prefix]) prefix++
        var suffix=0
        while(suffix<minOf(before.text.length-prefix,text.length-prefix) && before.text[before.text.lastIndex-suffix]==text[text.lastIndex-suffix]) suffix++
        val flags=before.bold.take(prefix)+List(text.length-prefix-suffix) {before.bold.getOrNull((prefix-1).coerceAtLeast(0))?:false}+before.bold.takeLast(suffix)
        return setRuns(document,path,text,flags)
    }
    fun toggleBold(document:NoteDocument,path:List<Int>,start:Int,end:Int):NoteDocument {
        val block=blocks(document).first {it.path==path}
        val first=minOf(start,end);val last=maxOf(start,end)
        require(first>=0 && last<=block.text.length)
        if(first==last) return document
        val add=!(first until last).all {block.bold[it]}
        return setRuns(document,path,block.text,block.bold.mapIndexed {index,bold->if(index in first until last) add else bold})
    }
    private fun setRuns(document:NoteDocument,path:List<Int>,text:String,bold:List<Boolean>):NoteDocument {
        val root=JSONObject(encode(document));val runs=JSONArray();var start=0
        while(start<text.length) {
            var end=start+1
            while(end<text.length && bold[end]==bold[start]) end++
            val run=JSONObject().put("type","text").put("text",text.substring(start,end))
            if(bold[start]) run.put("marks",JSONArray().put(JSONObject().put("type","bold")))
            runs.put(run);start=end
        }
        node(root,path).put("content",runs)
        return NoteDocument(root.toString()).also {encode(it)}
    }
    fun append(document:NoteDocument,style:String):NoteDocument {
        require(style in setOf("paragraph","h1","h2","bulletList","orderedList","blockquote"))
        val root=JSONObject(encode(document))
        val paragraph=JSONObject().put("type","paragraph").put("content",JSONArray())
        val block=when(style) {
            "h1","h2" -> paragraph.put("type","heading").put("attrs",JSONObject().put("level",if(style=="h1") 1 else 2))
            "bulletList","orderedList" -> JSONObject().put("type",style).put("content",JSONArray().put(JSONObject().put("type","listItem").put("content",JSONArray().put(paragraph))))
            "blockquote" -> JSONObject().put("type",style).put("content",JSONArray().put(paragraph))
            else -> paragraph
        }
        val content=root.optJSONArray("content")?:JSONArray()
        val last=content.optJSONObject(content.length()-1)
        if(style in setOf("bulletList","orderedList") && last?.optString("type")==style) {
            last.getJSONArray("content").put(block.getJSONArray("content").getJSONObject(0))
        } else content.put(block)
        root.put("content",content)
        return NoteDocument(root.toString()).also {encode(it)}
    }
    const val MAX_BYTES=200*1024
    fun decode(json:String):NoteParseResult = try {
        require(json.toByteArray(Charsets.UTF_8).size<=MAX_BYTES)
        val raw=json.ifBlank {"{\"type\":\"doc\",\"content\":[]}"}
        val tokens=JSONTokener(raw)
        val root=tokens.nextValue()
        require(root is JSONObject && tokens.nextClean().code==0)
        validate(root,setOf("doc"),0)
        NoteParseResult(NoteDocument(raw))
    } catch(_:Exception) {NoteParseResult(null,"此心得含暂不支持的格式或内容损坏，已保留原文；请在网页查看和编辑。")}

    fun encode(document:NoteDocument):String {
        require(decode(document.json).document!=null) {"无法保存不支持的心得格式"}
        return document.json
    }

    private fun validate(node:JSONObject,allowed:Set<String>,depth:Int) {
        require(depth<=48)
        val type=node.getString("type")
        require(type in allowed)
        if(node.has("attrs")) node.getJSONObject("attrs")
        if(node.has("marks")) {
            require(type=="text")
            val marks=node.getJSONArray("marks")
            for(i in 0 until marks.length()) {
                val mark=marks.getJSONObject(i)
                require(mark.getString("type")=="bold" && mark.keys().asSequence().all {it=="type"})
            }
        }
        if(type=="text") {
            require(node.get("text") is String && !node.has("content"))
            require(node.keys().asSequence().all {it in setOf("type","text","marks")})
            return
        }
        if(type=="heading") require(node.getJSONObject("attrs").getInt("level") in 1..2)
        val blocks=setOf("paragraph","heading","blockquote","bulletList","orderedList")
        val children=when(type) {
            "paragraph","heading" -> setOf("text")
            "bulletList","orderedList" -> setOf("listItem")
            "doc","blockquote","listItem" -> blocks
            else -> error("Unsupported node")
        }
        if(type in setOf("bulletList","orderedList","blockquote","listItem")) {
            val content=node.getJSONArray("content")
            require(content.length()>0)
            if(type=="listItem") require(content.getJSONObject(0).getString("type")=="paragraph")
        }
        if(node.has("content")) {
            val content=node.getJSONArray("content")
            for(i in 0 until content.length()) validate(content.getJSONObject(i),children,depth+1)
        }
    }

    internal fun node(root:JSONObject,path:List<Int>):JSONObject = path.fold(root) {parent,index ->
        require(index>=0)
        parent.getJSONArray("content").getJSONObject(index)
    }

    fun replaceText(document:NoteDocument,path:List<Int>,text:String):NoteDocument {
        val root=JSONObject(encode(document))
        val target=node(root,path)
        require(target.getString("type")=="text")
        if(text.isEmpty()) {
            require(path.isNotEmpty())
            node(root,path.dropLast(1)).getJSONArray("content").remove(path.last())
        } else target.put("text",text)
        return NoteDocument(root.toString()).also {encode(it)}
    }
}
