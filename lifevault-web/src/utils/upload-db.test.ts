import 'fake-indexeddb/auto'
import { expect, it } from 'vitest'
import { uploadDB } from './upload-db'

it('retains file bytes and scopes recovered tasks to the owning account', async () => {
  await uploadDB.add(7, { id: 'persisted', fileName: 'a.jpg', state: 'queued' } as never, new File(['bytes'], 'a.jpg'))
  expect(await uploadDB.list(8)).toEqual([])
  expect((await uploadDB.list(7))[0].fileName).toBe('a.jpg')
  expect(await (await uploadDB.file(7, 'persisted'))!.text()).toBe('bytes')
  await uploadDB.save(7, { id: 'persisted', fileName: 'a.jpg', state: 'processing' } as never)
  expect(await (await uploadDB.file(7, 'persisted'))!.text()).toBe('bytes')
  await uploadDB.releaseFile(7, 'persisted')
  expect(await uploadDB.file(7, 'persisted')).toBeUndefined()
  expect((await uploadDB.list(7))[0].state).toBe('processing')
})
