from urllib.parse import urlparse
import os
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
base=os.environ['WBL_PREVIEW_TEST_URL']
target = urlparse(base)
if (target.scheme != 'https' or not target.hostname or not target.hostname.endswith('.vercel.app')
        or target.hostname == 'asset-wbl.vercel.app' or os.environ.get('WBL_PREVIEW_TEST_CONFIRM') != 'isolated-demo'):
 raise ValueError('Requires an explicitly confirmed demo preview')
out = Path(__file__).resolve().parent / 'screenshots' / 'preview' / 'chromium'
out.mkdir(parents=True, exist_ok=True)
with sync_playwright() as pw:
 b=pw.chromium.launch(args=['--use-angle=swiftshader','--enable-unsafe-swiftshader'])
 p=b.new_page(viewport={'width':1366,'height':768})
 def auth(route):
  headers=dict(route.request.headers)
  if urlparse(route.request.url).hostname==urlparse(base).hostname: headers['x-vercel-trusted-oidc-idp-token']=os.environ['VERCEL_OIDC_TOKEN']
  route.continue_(headers=headers)
 p.route('**/*',auth)
 p.goto(base+'/')
 p.get_by_label('Email',exact=True).fill('admin@demo.wbl.test')
 p.get_by_label('Kata sandi',exact=True).fill('DemoAdmin!2026')
 p.get_by_role('button',name='Masuk',exact=True).click()
 p.get_by_role('navigation',name='Navigasi utama').get_by_role('button',name='Lokasi aset',exact=True).click()
 with p.expect_response(lambda r: urlparse(r.url).hostname=='tiles.openfreemap.org' and '.pbf' in r.url and r.ok,timeout=90000):
  p.get_by_role('button',name='Peta',exact=True).click()
 attrib=p.locator('.maplibregl-ctrl-attrib-inner')
 expect(attrib).to_contain_text('OpenStreetMap')
 p.get_by_role('region',name='Pemetaan koordinat lokasi').screenshot(path=out / 'openfreemap.png')
 print('Preview login, vector tile and OSM attribution passed')
 b.close()
