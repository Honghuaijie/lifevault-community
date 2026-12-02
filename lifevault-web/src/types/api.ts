export interface ApiResponse<T> {
  code: number
  message: string
  data: T
}

export interface Account {
  id: number
  username: string
  status: number
  createdAt: string
  updatedAt: string
}

export interface Plan {
  id: number
  name: string
  description: string
  createdAt: string
  updatedAt: string
  eventCount: number
}

export interface Event {
  id: number
  planId: number
  name: string
  eventDate: string
  location: string
  /** Raw TipTap JSON returned by the API. Domain stores parse it into a document object. */
  noteJson: string
  createdAt: string
  updatedAt: string
}

export interface DeletedEvent extends Event {
  deletedAt: string
  purgeAt: string
}

export interface Media {
  id: number
  eventId: number
  mediaType: string
  uploadStatus: string
  processingStatus: string
  originalName: string
  mimeType: string
  sizeBytes: number | string
  sha256: string
  fingerprint: string
  processingError: string
  processedAt: string
  createdAt: string
  updatedAt: string
}

export interface DeletedMedia extends Media {
  deletedAt: string
  purgeAt: string
}

export interface UploadCredential {
  temporarySecretId: string
  temporarySecretKey: string
  sessionToken: string
  expiredAt: string
  region: string
  bucket: string
}

export class ApiError extends Error {
  readonly status: number
  readonly code: number

  constructor(message: string, status: number, code: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}
