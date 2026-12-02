// @vitest-environment jsdom
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { expect, it } from 'vitest'
import UploadTaskList from './UploadTaskList.vue'
import type { UploadTask } from '../stores/media'

it('explains skipped duplicates while preserving their cover status and event link', () => {
  const tasks = [{ id:'duplicate', eventId:2, fileName:'same.mp4', size:100, state:'processing', progress:100, mediaId:9, duplicate:true }] as unknown as UploadTask[]
  const view = mount(UploadTaskList,{props:{tasks},global:{plugins:[createPinia()],stubs:{RouterLink:true}}})
  expect(view.text()).toContain('文件已存在，已跳过重复上传')
  expect(view.text()).toContain('封面：处理中')
  expect(view.text()).not.toContain('已上传，封面处理中')
  expect(view.findComponent({ name:'RouterLink' }).attributes('to')).toBe('/events/2')
  expect(view.text()).not.toContain('文件：已保存')
})

it('distinguishes uploaded files from failed covers and uploading files', () => {
  const tasks = [
    {id:'cover',eventId:2,fileName:'saved.mp4',size:100,state:'cover_failed',progress:100,mediaId:9,error:'封面生成失败'},
    {id:'upload',eventId:2,fileName:'sending.mp4',size:100,state:'uploading',progress:60,error:''}
  ] as UploadTask[]
  const view = mount(UploadTaskList,{props:{tasks},global:{plugins:[createPinia()],stubs:{RouterLink:true}}})
  expect(view.text()).toContain('已上传，封面生成失败')
  expect(view.text()).toContain('文件：已保存')
  expect(view.text()).toContain('sending.mp4')
  expect(view.findAll('[role="progressbar"]')[1].attributes('aria-valuenow')).toBe('60')
})
