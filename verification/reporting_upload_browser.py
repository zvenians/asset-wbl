"""Prove a failed photo upload survives refresh without duplicating the report."""
import os
from pathlib import Path
from urllib.parse import urlparse
from uuid import uuid4
from playwright.sync_api import sync_playwright, expect
from browser_engine import launch

base = os.environ["WBL_LOCAL_TEST_URL"].rstrip("/")
if urlparse(base).hostname not in ("localhost", "127.0.0.1"):
    raise ValueError("Requires the local isolated test server")
output = Path(__file__).parent / "screenshots"
output.mkdir(exist_ok=True)
with sync_playwright() as pw:
    browser = launch(pw)
    page = browser.new_page(viewport={"width": 390, "height": 844})
    page.goto(base + "/pelaporan/")
    page.get_by_label("Email", exact=True).fill("reporter@demo.wbl.test")
    page.get_by_label("Kata sandi", exact=True).fill("DemoReport!2026")
    page.get_by_role("button", name="Masuk ke portal", exact=True).click()
    expect(page.get_by_role("heading", name="Laporan baru", exact=True)).to_be_visible()
    description = "SIMULASI pemulihan unggahan " + uuid4().hex
    page.get_by_label("Lokasi kejadian", exact=True).fill("SIMULASI ruang pemeriksaan")
    page.get_by_label("Uraian kejadian", exact=True).fill(description)
    photo = {"name": "SIMULASI-pemulihan.png", "mimeType": "image/png", "buffer": page.screenshot(type="png")}
    page.get_by_label("Foto pendukung (JPEG/PNG)", exact=True).set_input_files(photo)
    photo_route = "**/api/v1/reports/*/photos"
    page.route(photo_route, lambda route: route.abort())
    with page.expect_response(lambda response: response.request.method == "POST" and response.url.endswith("/api/v1/reports")) as created:
        page.get_by_role("button", name="Kirim laporan", exact=True).click()
    assert created.value.status == 201
    ticket = created.value.json()["id"]
    pending = page.get_by_text("Laporan sudah tercatat. Unggahan foto belum selesai;", exact=False)
    expect(page.get_by_role("button", name="Coba unggah foto lagi", exact=True)).to_be_enabled()
    expect(pending).to_be_visible()
    expect(page.get_by_text("Laporan tersimpan. Nomor tiket", exact=False)).not_to_be_visible()
    assert page.evaluate("sessionStorage.getItem('wbl_pending_report_photo')") == ticket
    page.reload()
    expect(pending).to_be_visible()
    expect(page.get_by_role("button", name="Coba unggah foto lagi", exact=True)).to_be_disabled()
    assert page.evaluate("sessionStorage.getItem('wbl_pending_report_photo')") == ticket
    page.unroute(photo_route)
    page.get_by_label("Foto pendukung (JPEG/PNG)", exact=True).set_input_files(photo)
    with page.expect_response(lambda response: response.request.method == "POST" and response.url.endswith("/" + ticket + "/photos")) as uploaded:
        page.get_by_role("button", name="Coba unggah foto lagi", exact=True).click()
    assert uploaded.value.status == 201, uploaded.value.text()
    expect(page.get_by_text("Laporan tersimpan. Nomor tiket " + ticket, exact=True)).to_be_visible()
    assert page.evaluate("sessionStorage.getItem('wbl_pending_report_photo')") is None
    page.reload()
    report = page.locator(".history article").filter(has_text=description)
    expect(report).to_have_count(1)
    report.get_by_role("button", name="Lihat foto", exact=True).click()
    expect(page.get_by_alt_text("Foto kerusakan yang dilampirkan", exact=True)).to_be_visible()
    page.screenshot(path=output / "portal-upload-recovered-after-refresh.png", animations="disabled")
    print("Unggahan portal gagal, pemulihan setelah refresh, satu tiket dan foto privat lulus.", flush=True)
    page.get_by_role("button", name="Tutup foto", exact=True).click()
    admin_api = pw.request.new_context(base_url=base + "/api/v1/")
    login = admin_api.post("auth/login", data={"email":"admin@demo.wbl.test","password":"DemoAdmin!2026"})
    assert login.ok, login.text()
    reviewed = admin_api.post("reports/" + ticket + "/review",
                              data={"accept":False,"reason":"SIMULASI uji notifikasi portal"},
                              headers={"Authorization":"Bearer " + login.json()["token"]})
    assert reviewed.ok, reviewed.text()
    notices = page.get_by_role("region", name="Notifikasi saya", exact=True)
    notices.get_by_role("button", name="Notifikasi", exact=False).click()
    item = notices.get_by_role("listitem").filter(has_text=ticket)
    expect(item.get_by_text("Laporan ditolak", exact=True)).to_be_visible()
    item.get_by_role("button", name="Tandai dibaca", exact=True).click()
    expect(item.get_by_text("Dibaca", exact=True)).to_be_visible()
    page.reload()
    notices.get_by_role("button", name="Notifikasi", exact=False).click()
    expect(item.get_by_text("Dibaca", exact=True)).to_be_visible()
    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth")
    page.screenshot(path=output / "portal-notification-read.png", animations="disabled")
    admin_api.dispose()
    print("Notifikasi hasil tinjauan dapat dibaca dan status tersimpan setelah refresh.", flush=True)
    browser.close()
