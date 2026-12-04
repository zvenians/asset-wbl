"""Exercise DocumentBrowser in the workspace UI using an in-memory archive."""
import os
from pathlib import Path
from urllib.parse import urlparse

from playwright.sync_api import expect, sync_playwright
from browser_engine import launch

base = os.environ["WBL_LOCAL_TEST_URL"]
if urlparse(base).hostname not in ("localhost", "127.0.0.1"):
    raise ValueError("Requires a local workspace server")

records = [
    dict(id=str(i), title=title, category="invoice", department="Estate",
         created_at="2026-01-01T00:00:00Z", version=1, filename="invoice.pdf",
         size_bytes=512, uploaded_by="Tester", first_uploaded_by="Tester", can_manage=i < 3)
    for i, title in enumerate(("Alpha", "Bravo", "Charlie", "Delta"))
]
archived = []


def api(route):
    path = urlparse(route.request.url).path
    if path.endswith("/document-archive"):
        route.fulfill(json=dict(items=records, total=len(records), folders=[], categories=[]))
    elif path.endswith("/metadata"):
        assert route.request.method == "PATCH" and route.request.post_data_json == {"archive": True}
        doc_id = path.split("/")[-2]
        archived.append(doc_id)
        if doc_id == "1":
            route.fulfill(status=409, json={"error": "Conflict"})
        else:
            records[:] = [item for item in records if item["id"] != doc_id]
            route.fulfill(json={})
    elif path.endswith("/file"):
        route.fulfill(content_type="text/plain", body="Preview fixture")
    elif path.endswith("/assets"):
        route.fulfill(json=dict(items=[], total=0))
    elif path.endswith("/auth/me"):
        route.fulfill(json={"ID": "test", "Role": "admin"})
    else:
        route.fulfill(json=[])


with sync_playwright() as pw:
    browser = launch(pw)
    page = browser.new_page(viewport={"width": 1366, "height": 850})
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.add_init_script("sessionStorage.setItem('wbl_token','fixture');sessionStorage.setItem('wbl_role','admin')")
    page.add_init_script("""
        Object.defineProperty(navigator, 'clipboard', {value: {
            writeText: async value => { window.copiedDocumentNames = value }
        }})
    """)
    page.route("**/api/**", api)
    page.goto(base)
    page.get_by_role("navigation", name="Navigasi utama").get_by_role("button", name="Dokumen", exact=True).click()
    panel = page.get_by_role("region", name="Tindakan dokumen")
    page.get_by_text("Alpha", exact=True).click()
    page.get_by_text("Charlie", exact=True).click(modifiers=["Shift"])
    expect(page.get_by_text("3 dipilih")).to_be_visible()
    page.get_by_text("Bravo", exact=True).click(modifiers=["Control"])
    expect(page.get_by_text("2 dipilih")).to_be_visible()
    page.get_by_role("button", name="Tampilan grid").click()
    expect(page.get_by_label("Pilih Charlie", exact=True)).to_be_checked()
    page.get_by_text("Delta", exact=True).click(button="right")
    expect(panel.get_by_text("Delta", exact=True)).to_be_visible()
    expect(panel.get_by_text("Kelola dokumen")).to_have_count(0)
    panel.get_by_role("button", name="Riwayat versi").click()
    expect(panel.get_by_text("Belum ada file.")).to_be_visible()
    panel.get_by_role("button", name="Tutup riwayat").click()
    panel.get_by_role("button", name="Pratinjau").click()
    expect(page.get_by_title("Pratinjau dokumen")).to_be_visible()
    page.get_by_role("button", name="Tutup pratinjau").click()
    panel.get_by_role("button", name="Tutup tindakan").press("Escape")
    expect(panel).to_have_count(0)
    page.get_by_label("Pilih semua di halaman ini").check()
    page.get_by_role("button", name="Tindakan pilihan").click()
    expect(panel.get_by_text("4 dokumen dipilih")).to_be_visible()
    panel.get_by_role("button", name="Salin nama dokumen").click()
    expect(panel.get_by_text("Nama dokumen disalin.")).to_be_visible()
    assert page.evaluate("window.copiedDocumentNames") == "Alpha\nBravo\nCharlie\nDelta"
    expect(panel.get_by_role("button", name="Arsipkan pilihan")).to_have_count(0)
    page.get_by_label("Pilih Delta", exact=True).uncheck()
    page.get_by_label("Pilih Charlie", exact=True).uncheck()
    page.get_by_text("Bravo", exact=True).click(button="right")
    panel.get_by_role("button", name="Arsipkan pilihan").click()
    page.get_by_role("button", name="Batal", exact=True).click()
    assert not archived
    panel.get_by_role("button", name="Arsipkan pilihan").click()
    page.get_by_role("button", name="Arsipkan", exact=True).click()
    expect(page.get_by_text("Gagal mengarsipkan: Bravo")).to_be_visible()
    expect(page.get_by_label("Pilih Alpha", exact=True)).to_have_count(0)
    expect(page.get_by_label("Pilih Bravo", exact=True)).not_to_be_checked()
    assert archived == ["0", "1"]
    page.set_viewport_size({"width": 390, "height": 844})
    page.get_by_label("Pilih Bravo", exact=True).focus()
    page.keyboard.press("Space")
    page.get_by_role("button", name="Tindakan pilihan").press("Enter")
    expect(panel.get_by_role("button", name="Pratinjau")).to_be_visible()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    screenshots = Path(__file__).resolve().parent / "screenshots"
    screenshots.mkdir(exist_ok=True)
    for width in (390, 1366):
        page.set_viewport_size({"width": width, "height": 844})
        page.screenshot(path=screenshots / f"document-selection-{width}.png")
    assert not errors, errors
    browser.close()
