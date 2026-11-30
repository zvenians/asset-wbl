import { timingSafeEqual } from 'node:crypto'
import type { IncomingMessage, ServerResponse } from 'node:http'
import { del, put } from '@vercel/blob'

type FunctionRequest = IncomingMessage & { body?: unknown }

function firstHeader(request: FunctionRequest, name: string): string {
  const value = request.headers[name]
  return Array.isArray(value) ? (value[0] ?? '') : (value ?? '')
}

function authorized(request: FunctionRequest): boolean {
  const expected = process.env.BLOB_INTERNAL_SECRET
  const actual = firstHeader(request, 'authorization').replace(/^Bearer\s+/i, '')
  if (!expected || actual.length !== expected.length) return false
  return timingSafeEqual(Buffer.from(actual), Buffer.from(expected))
}

async function readBody(request: FunctionRequest): Promise<Buffer> {
  if (Buffer.isBuffer(request.body)) return request.body
  if (typeof request.body === 'string') return Buffer.from(request.body)
  if (request.body && typeof request.body === 'object') {
    return Buffer.from(JSON.stringify(request.body))
  }
  const chunks: Buffer[] = []
  for await (const chunk of request) chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk))
  return Buffer.concat(chunks)
}

function send(response: ServerResponse, status: number, body?: string): void {
  response.statusCode = status
  if (body !== undefined) response.setHeader('Content-Type', 'application/json')
  response.end(body)
}

export default async function handler(request: FunctionRequest, response: ServerResponse): Promise<void> {
  if (!authorized(request)) {
    send(response, 401, JSON.stringify({ error: 'Unauthorized' }))
    return
  }

  if (request.method === 'POST') {
    const pathname = firstHeader(request, 'x-blob-path')
    const body = await readBody(request)
    if (!pathname || body.length === 0) {
      send(response, 400, JSON.stringify({ error: 'Invalid upload' }))
      return
    }
    const blob = await put(pathname, body, {
      access: 'private',
      addRandomSuffix: false,
      contentType: firstHeader(request, 'content-type') || 'application/octet-stream',
    })
    send(response, 200, JSON.stringify({ url: blob.url }))
    return
  }

  if (request.method === 'DELETE') {
    const body = JSON.parse((await readBody(request)).toString('utf8')) as { url?: string }
    if (!body.url) {
      send(response, 400, JSON.stringify({ error: 'Invalid delete' }))
      return
    }
    await del(body.url)
    send(response, 204)
    return
  }

  send(response, 405, JSON.stringify({ error: 'Method not allowed' }))
}
