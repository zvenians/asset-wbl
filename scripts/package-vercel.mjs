import { cp, mkdir, rm } from 'node:fs/promises'

const source = new URL('../apps/reporting-portal/dist/', import.meta.url)
const destination = new URL('../apps/workspace/dist/pelaporan/', import.meta.url)

await rm(destination, { recursive: true, force: true })
await mkdir(destination, { recursive: true })
await cp(source, destination, { recursive: true })
