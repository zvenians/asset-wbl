import { test } from 'node:test'
import assert from 'node:assert/strict'
import type { IncomingMessage, ServerResponse } from 'node:http'
import handler from '../api/blob-store.ts'

test('private bridge rejects unauthenticated and cross-namespace operations', async () => {
  const oldSecret = process.env.BLOB_INTERNAL_SECRET
  const oldPrefix = process.env.WBL_STORAGE_PREFIX
  process.env.BLOB_INTERNAL_SECRET = 'isolated-test-only'
  process.env.WBL_STORAGE_PREFIX = 'wbl-preview-enterprise'
  async function call(method: string, authorization: string, pathname = '', body?: object) {
    let result = ''
    const response = { statusCode: 200, setHeader() {}, end(value?: string) { result = value || '' } }
    const request = { method, headers: { authorization, 'x-blob-path': pathname }, body: body && Buffer.from(JSON.stringify(body)) }
    await handler(request as unknown as IncomingMessage, response as unknown as ServerResponse)
    return { code: response.statusCode, result }
  }
  try {
    assert.equal((await call('POST', '')).code, 401)
    assert.equal((await call('POST', 'Bearer incorrect')).code, 401)
    for (const path of ['wbl-demo/photo.png', 'wbl-preview-enterprise/../wbl-demo/photo.png', 'wbl-preview-enterprise/', 'wbl-preview-enterprise/.', 'wbl-preview-enterprise/..']) {
      assert.equal((await call('POST', 'Bearer isolated-test-only', path, {})).code, 400)
    }
    assert.equal((await call('DELETE', 'Bearer isolated-test-only', '', { url: 'https://store.private.blob.vercel-storage.com/wbl-demo/photo.png' })).code, 403)
    assert.equal((await call('DELETE', 'Bearer isolated-test-only', '', { url: 'https://store.private.blob.vercel-storage.com/wbl-preview-enterprise/%2e%2e%2fphoto.png' })).code, 403)
    assert.equal((await call('DELETE', 'Bearer isolated-test-only', '', { url: 'invalid' })).code, 400)
    assert.equal((await call('GET', 'Bearer isolated-test-only')).code, 405)
    process.env.WBL_STORAGE_PREFIX = '../production'
    assert.equal((await call('POST', 'Bearer isolated-test-only')).code, 503)
  } finally {
    if (oldSecret === undefined) delete process.env.BLOB_INTERNAL_SECRET
    else process.env.BLOB_INTERNAL_SECRET = oldSecret
    if (oldPrefix === undefined) delete process.env.WBL_STORAGE_PREFIX
    else process.env.WBL_STORAGE_PREFIX = oldPrefix
  }
})
