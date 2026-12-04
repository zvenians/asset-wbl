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

  const prefix = process.env.WBL_STORAGE_PREFIX || 'wbl-demo'
  if (!/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$/.test(prefix)) {
    send(response, 503, JSON.stringify({ error: 'Invalid storage namespace' }))
    return
  }
  const ownedPath = (pathname: string): boolean => pathname.startsWith(prefix + '/') && /^[a-zA-Z0-9][a-zA-Z0-9._-]*$/.test(pathname.slice(prefix.length + 1))

  if (request.method === 'POST') {
    const pathname = firstHeader(request, 'x-blob-path')
    const body = await readBody(request)
    if (!ownedPath(pathname) || body.length === 0) {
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
    let pathname: string
    try { pathname = decodeURIComponent(new URL(body.url).pathname).replace(/^\//, '') }
    catch { send(response, 400, JSON.stringify({ error: 'Invalid URL' })); return }
    if (!ownedPath(pathname)) {
      send(response, 403, JSON.stringify({ error: 'Storage namespace does not match' }))
      return
    }
    await del(body.url)
    send(response, 204)
    return
  }

  send(response, 405, JSON.stringify({ error: 'Method not allowed' }))
}
