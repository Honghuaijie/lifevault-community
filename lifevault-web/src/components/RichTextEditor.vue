<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import type { JSONContent } from '@tiptap/core'
import { EditorContent, useEditor } from '@tiptap/vue-3'
import StarterKit from '@tiptap/starter-kit'
import Placeholder from '@tiptap/extension-placeholder'
import { normalizeNoteDocument } from '../utils/note'

const props = withDefaults(defineProps<{ modelValue: JSONContent; editable?: boolean; placeholder?: string }>(), {
  editable: true,
  placeholder: '记录这次经历…'
})
const emit = defineEmits<{ 'update:modelValue': [value: JSONContent] }>()

const editor = useEditor({
  content: normalizeNoteDocument(props.modelValue),
  editable: props.editable,
  extensions: [
    StarterKit.configure({
      blockquote: {},
      bulletList: {},
      code: false,
      codeBlock: false,
      dropcursor: false,
      gapcursor: false,
      hardBreak: false,
      heading: { levels: [1, 2] },
      horizontalRule: false,
      italic: false,
      orderedList: {},
      strike: false
    }),
    Placeholder.configure({ placeholder: props.placeholder })
  ],
  onUpdate: ({ editor: instance }) => {
    emit('update:modelValue', normalizeNoteDocument(instance.getJSON()))
  }
})

watch(() => props.editable, (value) => editor.value?.setEditable(value))

watch(() => props.modelValue, (value) => {
  if (!editor.value) return
  const next = normalizeNoteDocument(value)
  if (JSON.stringify(editor.value.getJSON()) !== JSON.stringify(next)) {
    editor.value.commands.setContent(next, false)
  }
}, { deep: true })

onBeforeUnmount(() => editor.value?.destroy())
</script>

<template>
  <div class="rounded-xl border border-slate-300 bg-white" :class="{ 'bg-slate-50': !editable }">
    <div v-if="editable && editor" class="flex flex-wrap gap-1 border-b border-slate-200 p-2">
      <button class="rounded px-2 py-1 text-sm hover:bg-slate-100" type="button" :class="{ 'bg-slate-200': editor.isActive('heading', { level: 1 }) }" @click="editor.chain().focus().toggleHeading({ level: 1 }).run()">H1</button>
      <button class="rounded px-2 py-1 text-sm hover:bg-slate-100" type="button" :class="{ 'bg-slate-200': editor.isActive('heading', { level: 2 }) }" @click="editor.chain().focus().toggleHeading({ level: 2 }).run()">H2</button>
      <button class="rounded px-2 py-1 text-sm font-bold hover:bg-slate-100" type="button" :class="{ 'bg-slate-200': editor.isActive('bold') }" @click="editor.chain().focus().toggleBold().run()">B</button>
      <button class="rounded px-2 py-1 text-sm hover:bg-slate-100" type="button" :class="{ 'bg-slate-200': editor.isActive('bulletList') }" @click="editor.chain().focus().toggleBulletList().run()">无序列表</button>
      <button class="rounded px-2 py-1 text-sm hover:bg-slate-100" type="button" :class="{ 'bg-slate-200': editor.isActive('orderedList') }" @click="editor.chain().focus().toggleOrderedList().run()">有序列表</button>
      <button class="rounded px-2 py-1 text-sm hover:bg-slate-100" type="button" :class="{ 'bg-slate-200': editor.isActive('blockquote') }" @click="editor.chain().focus().toggleBlockquote().run()">引用</button>
    </div>
    <EditorContent v-if="editor" class="note-editor min-h-40 p-4" :editor="editor" />
  </div>
</template>
