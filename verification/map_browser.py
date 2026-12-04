"""Verify saved points and the MapLibre worker in the built workspace."""
import os
from pathlib import Path
from urllib.parse import urlparse
from uuid import uuid4

from playwright.sync_api import expect, sync_playwright

base = os.environ["WBL_LOCAL_TEST_URL"].rstrip("/")
if urlparse(base).hostname not in ("127.0.0.1", "localhost"):
    raise ValueError("Requires an isolated local server")
out = Path(__file__).parent / "screenshots"
with sync_playwright() as pw:
    browser = pw.chromium.launch(args=["--use-angle=swiftshader", "--enable-unsafe-swiftshader"])
    page = browser.new_page(viewport={"width": 1366, "height": 768}, reduced_motion="reduce")
    page.goto(base)
    page.get_by_label("Email", exact=True).fill("admin@demo.wbl.test")
    page.get_by_label("Kata sandi", exact=True).fill("DemoAdmin!2026")
    page.get_by_role("button", name="Masuk", exact=True).click()
    expect(page.get_by_role("heading", name="Ringkasan aset")).to_be_visible()
    token = page.evaluate("sessionStorage.getItem('wbl_token')")
    api = pw.request.new_context(base_url=base + "/api/v1/", extra_http_headers={"Authorization": "Bearer " + token})
    unit = api.get("master/units").json()[0]
    label = "SIMULASI MapLibre " + uuid4().hex[:10]
    location = api.post("locations/metadata", data={
        "name": label, "unit_id": unit["id"], "reason": "Simulasi pengujian marker",
    })
    assert location.ok, location.text()
    point = api.patch("locations/" + location.json()["id"] + "/coordinates", data={
        "latitude": -1.233, "longitude": 116.809, "source": "SIMULASI",
        "reason": "Simulasi pengujian marker",
    })
    assert point.ok, point.text()
    nav = page.get_by_role("navigation", name="Navigasi utama")
    nav.get_by_role("button", name="Lokasi aset", exact=True).click()
    page.get_by_role("button", name="Peta", exact=True).click()
    work = page.get_by_role("region", name="Pemetaan koordinat lokasi")
    work.get_by_label("Cari lokasi", exact=True).fill(label)
    expect(work.locator("aside button")).to_have_count(1)
    fit = work.get_by_role("button", name="Tampilkan semua titik hasil filter", exact=True)
    expect(fit).to_be_enabled()
    canvas = work.locator("canvas").first
    canvas.scroll_into_view_if_needed()
    # The fit action centers the only matching marker. Wait for source repaint before clicking.
    fit.click()
    expect(canvas).to_be_visible()
    box = canvas.bounding_box()
    canvas.click(position={"x": box["width"] / 2, "y": box["height"] / 2})
    expect(work.locator(".maplibregl-popup")).to_contain_text(label)
    expect(work.get_by_text("Titik formulir berubah.", exact=False)).not_to_be_visible()
    out.mkdir(exist_ok=True)
    work.screenshot(path=out / "map-fit-popup.png", animations="disabled")
    page.set_viewport_size({"width": 390, "height": 844})
    page.wait_for_function("document.documentElement.scrollWidth<=innerWidth", timeout=5000)
    page.screenshot(path=out / "map-mobile.png", animations="disabled")
    api.dispose()
    browser.close()
print("MapLibre worker, fit filter, popup titik tercatat, dan viewport ponsel lulus.")
