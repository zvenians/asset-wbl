"""Exercise disposal against a local server backed by a disposable seeded database."""

import binascii
import os
from browser_engine import launch
from pathlib import Path
import struct
from urllib.parse import urlparse
from uuid import uuid4
import zlib

from playwright.sync_api import expect, sync_playwright


def png(red):
    def chunk(kind, data):
        return (
            struct.pack(">I", len(data))
            + kind
            + data
            + struct.pack(">I", binascii.crc32(kind + data))
        )

    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress(bytes([0, red, 0, 0])))
        + chunk(b"IEND", b"")
    )


base = os.environ["WBL_LOCAL_TEST_URL"]
if urlparse(base).hostname not in ("localhost", "127.0.0.1"):
    raise ValueError("Use a disposable database on a local server.")
out = Path(__file__).resolve().parent / "screenshots"
with sync_playwright() as pw:
    browser = launch(pw)
    page = browser.new_page(
        viewport={"width": 1366, "height": 768}, reduced_motion="reduce"
    )
    page.goto(base)
    page.get_by_label("Email", exact=True).fill("staff@demo.wbl.test")
    page.get_by_label("Kata sandi", exact=True).fill("DemoStaff!2026")
    page.get_by_role("button", name="Masuk", exact=True).click()
    expect(page.get_by_role("heading", name="Ringkasan aset")).to_be_visible()
    api = pw.request.new_context(
        base_url=base + "/api/v1/",
        extra_http_headers={
            "Authorization": "Bearer "
            + page.evaluate("sessionStorage.getItem('wbl_token')")
        },
    )
    category = api.get("master/categories").json()[0]["id"]
    unit = api.get("master/units").json()[0]["id"]
    numbers = ["UJI-" + uuid4().hex[:12] for _ in range(2)]
    assets = []
    for number in numbers:
        result = api.post(
            "assets",
            data={
                "inventory_no": number,
                "name": "Kursi uji " + number,
                "category_id": category,
                "unit_id": unit,
                "acquired_on": "2025-01-10",
                "purchase_cost": "1200000",
            },
        )
        assert result.ok, result.text()
        assets.append(result.json()["id"])
    other = api.post(
        "disposals", data={"asset_id": assets[1], "draft": True, "reason": "lainnya"}
    )
    assert other.ok, other.text()
    page.get_by_role("navigation", name="Navigasi utama").get_by_role(
        "button", name="Disposal", exact=True
    ).click()
    form = page.locator(".disposal-form")
    form.get_by_label("Cari nomor atau nama aset").fill(numbers[0])
    form.get_by_role("button", name=numbers[0], exact=False).click()
    form.get_by_role("combobox", name="Alasan", exact=False).select_option("lainnya")
    with page.expect_response(
        lambda r: r.url.endswith("/disposals") and r.request.method == "POST"
    ) as created:
        form.get_by_role("button", name="Simpan draf").click()
    assert created.value.status == 201
    draft = created.value.json()["id"]
    review = page.locator(".disposal-review")
    expect(review.get_by_role("heading", name="Lanjutkan draf")).to_be_visible()
    page.screenshot(path=out / "disposal-form.png")
    review.get_by_role("tab",name="Dokumen dan foto").click()
    upload = review.locator(".disposal-upload").filter(
        has=page.get_by_role("heading", name="Tambah foto bukti")
    )
    photos = [
        {"name": f"inspeksi-{i}.png", "mimeType": "image/png", "buffer": png(i)}
        for i in (128, 230)
    ]
    upload.get_by_label("Pilih foto JPEG atau PNG").set_input_files(photos)
    for purpose in upload.get_by_label("Tujuan foto",exact=False).all():
        purpose.select_option("inspection")
    upload.get_by_role("button", name="Unggah file").click()
    expect(upload.get_by_text("2 dari 2 tersimpan", exact=False)).to_be_visible()
    page.screenshot(path=out / "evidence-uploader.png")
    ids = api.get("disposals/" + draft + "/photos").json()
    assert len(ids) == 2
    assert all(photo["purpose"] == "inspection" for photo in ids)
    page.route(
        "**/photos/" + ids[0]["id"] + "?size=thumbnail",
        lambda route: route.fulfill(status=404, body="{}"),
    )
    review.get_by_role("button", name="Lihat 2 foto").click()
    gallery = page.get_by_role("dialog", name="Galeri foto bukti")
    expect(gallery.get_by_text("Pratinjau tidak tersedia")).to_be_visible()
    gallery.get_by_role("button", name=ids[1]["filename"]).click()
    expect(gallery.get_by_role("link", name="Unduh foto asli")).to_be_visible()
    page.screenshot(path=out / "galeri-foto.png")
    page.keyboard.press("Escape")
    expect(gallery).to_have_count(0)
    # Hold the transport while switching records. The new request must keep its own queue.
    pending = []
    url = base + "/api/v1/disposals/" + draft + "/photos"

    def hold(route):
        if route.request.method == "POST":
            pending.append(route)
        else:
            route.continue_()

    page.route(url, hold)
    upload.get_by_label("Pilih foto JPEG atau PNG").set_input_files(
        {"name": "tertunda.png", "mimeType": "image/png", "buffer": png(1)}
    )
    upload.get_by_label("Tujuan foto",exact=False).select_option("condition")
    with page.expect_request(lambda r: r.url == url and r.method == "POST"):
        upload.get_by_role("button", name="Unggah file").click()
    register = page.get_by_role("region", name="Riwayat pengajuan", exact=True)
    register.locator("tbody tr").filter(has_text=numbers[1]).get_by_role("button", name="Buka pengajuan", exact=False).click()
    expect(review).to_contain_text(numbers[1])
    assert pending
    pending[0].abort()
    expect(review.get_by_text("tertunda.png", exact=False)).to_have_count(0)
    assert api.get("disposals/" + other.json()["id"] + "/photos").json() == []
    page.unroute(url, hold)
    register.locator("tbody tr").filter(has_text=numbers[0]).get_by_role("button", name="Buka pengajuan", exact=False).click()
    expect(review).to_contain_text(numbers[0])
    editor = review.locator("form.disposal-revision")
    editor.get_by_label("Uraian", exact=True).fill(
        "Pengajuan uji dengan dokumentasi lengkap."
    )
    docs = editor.locator(".disposal-upload")
    docs.get_by_label("Pilih PDF, JPEG, atau PNG").set_input_files(photos[0])
    docs.get_by_role("button", name="Unggah file").click()
    expect(editor.get_by_role("checkbox").first).to_be_checked()
    with page.expect_response(
        lambda r: r.url.endswith("/" + draft + "/draft") and r.request.method == "PUT"
    ) as submitted:
        editor.get_by_role("button", name="Kirim draf").click()
    assert submitted.value.ok, submitted.value.text()
    assert submitted.value.json()["status"] == "submitted"
    register.locator("tbody tr").filter(has_text=numbers[0]).get_by_role("button", name="Buka pengajuan", exact=False).click()
    review.get_by_role("tab",name="Riwayat",exact=True).click()
    expect(review.get_by_role("heading", name="Riwayat keputusan")).to_be_visible()
    review.locator(".disposal-timeline").scroll_into_view_if_needed()
    page.screenshot(path=out / "riwayat-keputusan.png")
    admin = browser.new_page(viewport={"width": 1366, "height": 768}, reduced_motion="reduce")
    admin.goto(base)
    admin.get_by_label("Email", exact=True).fill("admin@demo.wbl.test")
    admin.get_by_label("Kata sandi", exact=True).fill("DemoAdmin!2026")
    admin.get_by_role("button", name="Masuk", exact=True).click()
    admin.get_by_role("navigation", name="Navigasi utama").get_by_role(
        "button", name="Disposal", exact=True
    ).click()
    record = admin.get_by_role("region", name="Riwayat pengajuan", exact=True).locator("tbody tr").filter(has_text=numbers[0])
    record.get_by_role("button", name="Buka pengajuan", exact=False).click()
    decision = admin.locator(".disposal-decision")

    def decide(action, label):
        with admin.expect_response(
            lambda r: r.url.endswith("/" + draft + "/transition")
        ) as response:
            decision.get_by_role("button", name=label, exact=True).click()
        assert response.value.ok, response.value.text()
        assert response.value.json()["status"] == action

    for action,label,status,text in [("verify","Verifikasi aset","accounting","Peninjauan akuntansi"),("account","Selesaikan review Accounting","pending_approval","Menunggu persetujuan")]:
        decision.get_by_label("Tindakan").select_option(action)
        decision.get_by_label("Catatan").fill("Bukti dan angka telah ditinjau.")
        decide(status,label)
        expect(record).to_contain_text(text)
        record.get_by_role("button", name="Buka pengajuan", exact=False).click()
    decision.get_by_label("Tindakan").select_option("approve")
    decide("approved", "Setujui")
    expect(record).to_contain_text("Disetujui")
    record.get_by_role("button", name="Buka pengajuan", exact=False).click()
    decision.get_by_label("Tindakan").select_option("complete")
    decision.get_by_label("Catatan").fill("Realisasi uji dengan berita acara.")
    decision.get_by_label("Tanggal efektif").fill(
        decision.get_by_label("Tanggal efektif").get_attribute("max")
    )
    decision.get_by_label("Metode disposal").select_option("dihapuskan")
    decision.get_by_label("Biaya disposal").fill("1500")
    decision.get_by_label("Pilih PDF, JPEG, atau PNG").set_input_files(
        {"name": "berita-acara.png", "mimeType": "image/png", "buffer": png(85)}
    )
    decision.get_by_role("button", name="Unggah file").click()
    expect(
        decision.get_by_role("checkbox", name="berita-acara.png", exact=False)
    ).to_be_checked()
    decide("completed", "Realisasikan")
    expect(record).to_contain_text("Selesai")
    record.get_by_role("button", name="Buka pengajuan", exact=False).click()
    admin.locator(".disposal-review").scroll_into_view_if_needed()
    admin.screenshot(path=out / "detail-disposal.png")
    admin.get_by_role("tab",name="Snapshot realisasi",exact=True).click()
    expect(admin.get_by_role("heading", name="Nilai saat realisasi")).to_be_visible()
    assert api.get("assets", params={"q": numbers[0]}).json()["items"] == []
    expect(admin.locator(".statement-balances")).to_contain_text("Rp1.200.000")
    admin.locator(".record-statement").scroll_into_view_if_needed()
    admin.screenshot(path=out / "keuangan-disposal.png")
    admin.get_by_role("tab",name="Riwayat",exact=True).click()
    admin.locator(".disposal-timeline").scroll_into_view_if_needed()
    admin.screenshot(path=out / "riwayat-keputusan.png")
    print(
        "Draf, bukti, galeri, pengajuan, persetujuan, realisasi, nilai simulasi, dan arsip aset lulus."
    )
    admin.get_by_role("tab", name="Analisis").click()
    analytics = admin.get_by_role("region", name="Analisis disposal")
    expect(analytics.get_by_text("Total pengajuan")).to_be_visible()
    admin.screenshot(path=out / "dashboard-disposal.png", animations="disabled")
    analytics.get_by_label("Status", exact=True).click()
    with admin.expect_response(
        lambda r: "/disposals/analytics?" in r.url and "status=completed" in r.url
    ) as filtered:
        admin.get_by_role("option", name="Selesai", exact=True).click()
    for label,signature in [("Unduh Excel",b"PK"),("Unduh PDF",b"%PDF-")]:
        with admin.expect_download() as report:
            analytics.get_by_role("button",name=label).click()
        assert report.value.path().read_bytes().startswith(signature)
    totals = filtered.value.json()
    assert totals["total"] >= 1 and totals["total"] == totals["statuses"]["completed"]
    assert totals["finance"]["snapshots"] >= 1
    staff_summary = api.get("disposals/analytics").json()
    assert staff_summary["finance"] is None
    analytics.get_by_label("Dari tanggal").fill("2099-01-01")
    expect(
        analytics.get_by_text("Tidak ada pengajuan pada pilihan ini.")
    ).to_be_visible()
    api.dispose()
    browser.close()
