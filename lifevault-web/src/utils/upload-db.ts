import type { UploadTask } from '../stores/media'

type StoredTask = Omit<UploadTask, 'file'> & { ownerId: number }
const databaseName = 'lifevault-uploads-v1'

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (!globalThis.indexedDB) return reject(new Error('当前浏览器无法保存上传队列，请使用普通浏览窗口'))
    const request = indexedDB.open(databaseName, 1)
    request.onupgradeneeded = () => {
      const db = request.result
      db.createObjectStore('tasks', { keyPath: ['ownerId', 'id'] }).createIndex('owner', 'ownerId')
      db.createObjectStore('files')
    }
    request.onerror = () => reject(request.error)
    request.onblocked = () => reject(new Error('上传队列存储被其他页面占用，请关闭旧页面后重试'))
    request.onsuccess = () => resolve(request.result)
  })
}

async function transaction<T>(stores: string[], mode: IDBTransactionMode, run: (tx: IDBTransaction) => IDBRequest<T> | void): Promise<T> {
  const db = await open()
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction(stores, mode)
      let request: IDBRequest<T> | void
      try { request = run(tx) } catch (error) { tx.abort(); reject(error); return }
      tx.oncomplete = () => resolve(request ? request.result : undefined as T)
      tx.onerror = () => reject(tx.error || new Error('上传队列保存失败'))
      tx.onabort = () => reject(tx.error || new Error('上传队列保存已中断'))
    })
  } finally { db.close() }
}

// Explicit JSON metadata avoids Vue proxies and excludes File/credentials.
function record(ownerId: number, task: UploadTask): StoredTask {
  const { file: _file, ...metadata } = task
  return JSON.parse(JSON.stringify({ ...metadata, ownerId })) as StoredTask
}

export const uploadDB = {
  async add(ownerId: number, task: UploadTask, file: File): Promise<void> {
    await transaction(['tasks', 'files'], 'readwrite', tx => {
      tx.objectStore('tasks').put(record(ownerId, task))
      tx.objectStore('files').put(file, [ownerId, task.id])
    })
  },
  async save(ownerId: number, task: UploadTask): Promise<void> {
    await transaction(['tasks'], 'readwrite', tx => { tx.objectStore('tasks').put(record(ownerId, task)) })
  },
  async list(ownerId: number): Promise<UploadTask[]> {
    return transaction(['tasks'], 'readonly', tx => tx.objectStore('tasks').index('owner').getAll(ownerId))
  },
  async get(ownerId: number, id: string): Promise<UploadTask | undefined> {
    return transaction(['tasks'], 'readonly', tx => tx.objectStore('tasks').get([ownerId, id]))
  },
  async file(ownerId: number, id: string): Promise<Blob | undefined> {
    return transaction(['files'], 'readonly', tx => tx.objectStore('files').get([ownerId, id]))
  },
  async releaseFile(ownerId: number, id: string): Promise<void> {
    await transaction(['files'], 'readwrite', tx => { tx.objectStore('files').delete([ownerId, id]) })
  }
}
