import { timingSafeEqual } from 'node:crypto'
import { del, put } from '@vercel/blob'

function authorized(request: Request): boolean {
  const expected = process.env.BLOB_INTERNAL_SECRET
  const actual = request.headers.get('authorization')?.replace(/^Bearer\s+/i, '') ?? ''
  if (!expected || actual.length !== expected.length) return false
  return timingSafeEqual(Buffer.from(actual), Buffer.from(expected))
}

export default async function handler(request: Request): Promise<Response> {
  if (!authorized(request)) return new Response('Unauthorized', { status: 401 })

  if (request.method === 'POST') {
    const pathname = request.headers.get('x-blob-path')
    if (!pathname || !request.body) return new Response('Invalid upload', { status: 400 })
    const blob = await put(pathname, request.body, {
      access: 'private',
      addRandomSuffix: false,
      contentType: request.headers.get('content-type') ?? 'application/octet-stream',
    })
    return Response.json({ url: blob.url })
  }

  if (request.method === 'DELETE') {
    const body = (await request.json()) as { url?: string }
    if (!body.url) return new Response('Invalid delete', { status: 400 })
    await del(body.url)
    return new Response(null, { status: 204 })
  }

  return new Response('Method not allowed', { status: 405 })
}
