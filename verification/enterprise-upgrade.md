# Enterprise upgrade evidence

## Document archive implementation

- Coss UI Input, Button and Table reused for the archive explorer.
- Virtual folders group original document creation timestamps in Asia/Makassar. Objects are not moved.
- GET /api/v1/document-archive supports q, department, category, month, page and page_size. Results and folder counts are limited to documents visible to the authenticated role.
- Migration 00029 adds optional department metadata and folder query indexes without rewriting document IDs, expiry dates, numbers or stored files.
- Upload identity comes from authenticated document versions and document PIC metadata. The browser cannot supply an uploader name.
- Generic archive upload hides document number and expiry; asset-linked upload retains these fields for existing workflows.
- Archive search, reporter authorization and month validation are covered by PostgreSQL integration tests. Browser tests exercise search, reset, grid view and viewport widths 1366, 768 and 390 in the existing Chromium/Firefox/WebKit CI matrix.

## Design rationale

Folder navigation carries the archive hierarchy; the table emphasizes file names and provenance. Instrument Sans and existing WBL tokens preserve identity. Icons identify folders and files. Grid mode supports visual browsing while list mode exposes metadata. No new decorative images or fonts were introduced.

## Delivery status

Verified implementation commit: abf8ec9. GitHub Actions run 47031137048 passed frontend, backend, forward migrations and integration/browser tests in Chromium, Firefox and WebKit. Archive browser tests passed search, reset, grid switching and no page overflow at 1366, 768 and 390 pixels. The desktop and mobile Chromium archive screenshots were also visually inspected. Screenshot artifacts are attached to that CI run. Local Go tests and both React/Vue production builds passed. Vercel preview build passed; private preview database migration and authenticated public preview operation have not been certified.

The complete enterprise upgrade is still in progress. This change covers archive browsing and upload metadata. Asset detail URLs and edit pages, broader table upgrades, maintenance approvals and cost accounting, map coordinates, document rename/archive/version workflows, expanded audit feed and all requested accounting checks are not certified complete by this change. Anti-Slop Delivery Gate remains pending actual browser results and visual review; a successful build alone is not a visual pass.
