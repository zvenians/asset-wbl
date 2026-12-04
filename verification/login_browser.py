from browser_engine import launch
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
import os
import re
from uuid import uuid4
from zipfile import ZipFile
from xml.etree import ElementTree

out = Path(__file__).resolve().parent / "screenshots"
from urllib.parse import urlparse, parse_qs

if urlparse(os.environ["WBL_LOCAL_TEST_URL"]).hostname not in (
    "localhost",
    "127.0.0.1",
):
    raise ValueError("Use the local seeded test database and server.")
with sync_playwright() as pw:
    browser = launch(pw)
    for mobile in (False, True):
        for portal in (False, True):
            name = "portal" if portal else "workspace"
            page = browser.new_page(
                viewport={
                    "width": 390 if mobile else 1366,
                    "height": 844 if mobile else 768,
                },
                reduced_motion="reduce",
            )
            page.goto(
                os.environ["WBL_LOCAL_TEST_URL"] + ("/pelaporan/" if portal else "/")
            )
            page.get_by_label("Email", exact=True).wait_for()
            page.evaluate("document.fonts.ready")
            for width in [390, 768, 1024] if mobile else [1920, 1440, 1366]:
                page.set_viewport_size(
                    {"width": width, "height": 844 if mobile else 768}
                )
                assert page.evaluate(
                    "document.documentElement.scrollWidth <= innerWidth"
                ), (name, width)
            page.set_viewport_size(
                {"width": 390 if mobile else 1366, "height": 844 if mobile else 768}
            )
            page.screenshot(
                path=out / (name + ("-mobile" if mobile else "-desktop") + ".png")
            )
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            user = "reporter" if portal else "admin"
            page.get_by_label("Email", exact=True).fill(user + "@demo.wbl.test")
            password = page.get_by_label("Kata sandi", exact=True)
            password.fill("DemoReport!2026" if portal else "DemoAdmin!2026")
            page.get_by_role("button", name=re.compile("Tampilkan")).click()
            expect(password).to_have_attribute("type", "text")
            page.get_by_role("button", name=re.compile("Sembunyikan")).click()
            expect(password).to_have_attribute("type", "password")
            with page.expect_response(lambda r: "/api/v1/auth/login" in r.url) as auth:
                page.get_by_role(
                    "button", name="Masuk ke portal" if portal else "Masuk", exact=True
                ).click()
            assert auth.value.status == 200
            expect(
                page.get_by_role(
                    "heading",
                    name="Laporan baru" if portal else "Ringkasan aset",
                    exact=True,
                ).first
            ).to_be_visible()
            if portal:
                expect(page.get_by_text("Ceritakan masalahnya.", exact=False)).to_have_count(0)
                expect(page.get_by_text("Nomor aset boleh dikosongkan.", exact=False)).to_be_visible()
            else:
                expect(page.get_by_text("Data demo Balikpapan Superblock", exact=True)).to_have_count(0)
                expect(page.locator(".metric-assets")).to_contain_text("Aset aktif")
                expect(page.locator(".metric-assets")).not_to_contain_text("Saldo aktif saat ini")
                expect(page.get_by_role("button", name="Tambah aset", exact=True)).to_be_visible()
            print(name, "mobile" if mobile else "desktop", "login and concise UI passed", flush=True)
            if not mobile and not portal:
                chart = page.locator(".activity-analysis")
                expect(chart.locator(".activity-plot button").first).to_be_visible()
                chart.get_by_label("Unit bisnis", exact=True).click()
                with page.expect_response(
                    lambda r: "/dashboard/activity?" in r.url and bool(parse_qs(urlparse(r.url).query).get("unit"))
                ) as filtered, page.expect_response(lambda r: "/api/v1/dashboard?" in r.url and bool(parse_qs(urlparse(r.url).query).get("unit"))) as summary:
                    page.get_by_role("option", name="Developer", exact=True).click()
                assert filtered.value.ok and filtered.value.json()
                assert summary.value.ok,summary.value.text()
                totals=summary.value.json()
                assert [row["name"] for row in totals["units"]]==["Developer"]
                assert totals["total_assets"]==totals["units"][0]["count"]
                expect(page.locator(".metric-assets .metric-number")).to_have_text(str(totals["total_assets"]))
                months=[row["month"] for row in filtered.value.json()]
                indices=[int(month[:4])*12+int(month[5:]) for month in months]
                assert indices==list(range(indices[0],indices[-1]+1))
                expect(chart.get_by_label("Unit bisnis", exact=True)).to_contain_text(
                    "Developer"
                )
                page.screenshot(path=out / "dashboard.png")
                chart.get_by_label("Dari tanggal", exact=True).fill("2099-01-01")
                expect(
                    chart.get_by_text(
                        "Tidak ada perolehan atau disposal pada pilihan ini."
                    )
                ).to_be_visible()
                page.keyboard.press("Control+k")
                palette = page.get_by_role("dialog", name="Cari halaman atau aset")
                palette.get_by_label("Cari aset atau buka modul").fill("SIM-PRL-0001")
                result = palette.get_by_role(
                    "button", name=re.compile(r" · SIM-PRL-0001$")
                )
                expect(result).to_be_visible()
                result.click()
                expect(page.get_by_role("button", name="Ubah data")).to_be_visible()
                page.get_by_role(
                    "button", name="Tutup detail", exact=False
                ).first.click()
                page.get_by_role("button", name="Inventaris", exact=True).click()
                grid = page.get_by_role("region", name="Daftar inventaris")
                with page.expect_response(
                    lambda r: "/api/v1/assets?" in r.url and "sort=name" in r.url
                ):
                    grid.get_by_role("button", name="Aset", exact=True).click()
                expect(
                    grid.get_by_role("columnheader", name=re.compile("^Aset"))
                ).to_have_attribute("aria-sort", "ascending")
                grid.locator(".inventory-advanced summary").click()
                with page.expect_response(lambda r: "/api/v1/assets?" in r.url and "condition=baik" in r.url):
                    grid.get_by_label("Kondisi aset",exact=True).select_option("baik")
                with page.expect_response(lambda r: "/api/v1/assets?" in r.url and "page_size=10" in r.url):
                    grid.get_by_label("Baris per halaman inventaris",exact=True).select_option("10")
                grid.get_by_role("button",name="Berikutnya",exact=True).click()
                expect(grid.get_by_text(re.compile(r"Halaman 2 dari"))).to_be_visible()
                page.locator(".inventory-asset").first.click()
                expect(page).to_have_url(re.compile(r"/assets/[0-9a-f-]+$"))
                page.get_by_role("button",name="Kembali ke daftar aset",exact=True).click()
                expect(grid.get_by_text(re.compile(r"Halaman 2 dari"))).to_be_visible()
                expect(grid.get_by_label("Baris per halaman inventaris",exact=True)).to_have_value("10")
                expect(grid.get_by_label("Kondisi aset",exact=True)).to_have_value("baik")
                grid.get_by_role("switch", name="Rapat").click()
                expect(grid.get_by_label("Tabel inventaris", exact=True)).to_have_attribute("aria-busy", "false")
                grid.locator("tbody").get_by_role("checkbox").first.check()
                with page.expect_download() as downloaded:
                    grid.get_by_role("button", name="Ekspor 1 aset terpilih").click()
                with ZipFile(downloaded.value.path()) as workbook:
                    sheet = ElementTree.fromstring(
                        workbook.read("xl/worksheets/sheet1.xml")
                    )
                    assert len(sheet.findall(".//{*}row")) == 2
                asset = page.locator(".inventory-asset").first
                expect(asset).to_be_visible()
                page.screenshot(path=out / "inventaris.png")
                page.locator(".inventory-preview").first.click()
                page.get_by_role("button", name="Ubah data").wait_for()
                page.screenshot(path=out / "detail-aset.png")
                page.get_by_role("button", name="Ubah data").click()
                page.get_by_label("Nama aset", exact=True).fill("  ")
                page.get_by_role("button", name="Simpan perubahan").click()
                expect(page.get_by_text("Isi nama aset.")).to_be_visible()
                expect(page.get_by_label("Nama aset", exact=True)).to_be_focused()
                page.get_by_role("combobox", name="Kondisi", exact=True).click()
                page.get_by_role("option", name="Rusak", exact=True).click()
                page.get_by_role("button", name="Batal", exact=True).click()
                page.get_by_role("button", name="Pindahkan aset", exact=True).click()
                page.get_by_role("combobox", name="Lokasi tujuan", exact=True).fill(
                    "lantai"
                )
                expect(page.get_by_role("option").first).to_be_visible()
                page.get_by_role("option").first.click()
                page.get_by_label("Alasan pemindahan").fill("Uji pembatalan mutasi")
                page.get_by_role("button", name="Batal", exact=True).click()
                page.get_by_role("button", name="Tutup detail", exact=True).click()
                with page.expect_response(lambda response: "/api/v1/assets?" in response.url and "kind=vehicle" in response.url):
                    page.get_by_role("navigation", name="Navigasi utama").get_by_role(
                        "button", name="Kendaraan", exact=True
                    ).click()
                expect(page.get_by_label("Tabel inventaris", exact=True)).to_have_attribute("aria-busy", "false")
                page.locator(".inventory-preview").first.click()
                archive = page.get_by_role("region", name="Arsip dokumen kendaraan")
                pdf = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n%%EOF\n"
                saved = []
                for category in ("stnk", "stnk", "bpkb"):
                    filename = category + "-uji.pdf"
                    with page.expect_response(
                        lambda r: (
                            r.request.method == "POST"
                            and r.url.endswith("/documents/" + category)
                        )
                    ) as response:
                        archive.get_by_label(
                            "Unggah " + category.upper()
                        ).set_input_files(
                            {
                                "name": filename,
                                "mimeType": "application/pdf",
                                "buffer": pdf,
                            }
                        )
                    assert response.value.ok, response.value.text()
                    saved.append(response.value.json())
                assert (
                    saved[0]["document"] == saved[1]["document"]
                    and saved[0]["number"] + 1 == saved[1]["number"]
                )
                assert saved[0]["document"] != saved[2]["document"]
                archive.get_by_role(
                    "button",
                    name="STNK v" + str(saved[0]["number"]) + " · stnk-uji.pdf",
                    exact=True,
                ).click()
                with page.expect_download() as actual:
                    archive.get_by_role("link", name="Unduh versi ini").click()
                assert actual.value.path().read_bytes() == pdf
                page.get_by_role("button", name="Tutup detail", exact=True).click()
                page.get_by_role("navigation", name="Navigasi utama").get_by_role("button", name="Dokumen", exact=True).click()
                browser_archive = page.locator(".archive-browser")
                expect(browser_archive.get_by_role("heading", name="Arsip Dokumen", exact=True)).to_be_visible()
                expect(browser_archive.locator("tbody tr").first).to_be_visible()
                with page.expect_response(lambda r: "/api/v1/document-archive?" in r.url and "q=tidak-ada-dokumen-uji" in r.url):
                    browser_archive.get_by_label("Cari nama dokumen").fill("tidak-ada-dokumen-uji")
                expect(browser_archive.get_by_role("heading", name="Tidak ada dokumen")).to_be_visible()
                browser_archive.get_by_role("button", name="Reset filter").click()
                expect(browser_archive.locator("tbody tr").first).to_be_visible()
                browser_archive.get_by_label("Cari nama dokumen").fill("Arsip lintas tahun pengujian")
                expect(browser_archive.locator("tbody tr")).to_have_count(2)
                browser_archive.get_by_label("Urutan dokumen",exact=True).select_option("title")
                folder_row=browser_archive.get_by_role("row").filter(has_text="Arsip lintas tahun pengujian 2001")
                folder_row.get_by_role("button",name="Arsip Dokumen / 2001 / Januari",exact=True).click()
                expect(browser_archive.get_by_role("navigation",name="Lokasi arsip")).to_contain_text("2001")
                expect(browser_archive.get_by_label("Cari nama dokumen")).to_have_value("")
                browser_archive.get_by_label("Dari tanggal upload",exact=True).fill("2001-01-01")
                browser_archive.get_by_label("Sampai tanggal upload",exact=True).fill("2001-12-31")
                expect(browser_archive.locator("tbody tr")).to_have_count(1)
                browser_archive.get_by_role("button", name="Reset filter").click()
                browser_archive.get_by_role("button", name="Tampilan grid").click()
                expect(browser_archive.locator(".archive-grid article").first).to_be_visible()
                for width in (1366, 768, 390):
                    page.set_viewport_size({"width": width, "height": 844})
                    page.wait_for_function("document.documentElement.scrollWidth <= innerWidth", timeout=3000)
                    page.screenshot(path=out / ("document-archive-" + str(width) + ".png"))
                print(
                    "Filter, validasi edit aset, dan pencarian lokasi lulus.",
                    flush=True,
                )
            if not mobile and not portal:
                page.set_viewport_size({"width":1366,"height":768})
                suffix = uuid4().hex[:8]
                headers = {"Authorization": "Bearer " + page.evaluate("sessionStorage.getItem('wbl_token')")}
                api_origin = os.environ["WBL_LOCAL_TEST_URL"] + "/api/v1/"
                units = page.request.get(api_origin + "master/units", headers=headers).json()
                categories = page.request.get(api_origin + "master/categories", headers=headers).json()
                category = next(item for item in categories if item["kind"] == "equipment")
                edit_fixture = page.request.post(api_origin + "assets", headers=headers, data={
                    "inventory_no": "SIM-EDIT-" + suffix, "name": "SIMULASI aset edit langsung",
                    "unit_id": units[0]["id"], "category_id": category["id"],
                    "acquired_on": "2026-01-15", "purchase_cost": "1200000", "life_months": 48,
                })
                assert edit_fixture.ok, edit_fixture.text()
                asset_id = edit_fixture.json()["id"]
                page.goto(os.environ["WBL_LOCAL_TEST_URL"] + "/assets/" + asset_id)
                page.get_by_role("button", name="Ubah data", exact=True).click()
                expect(page).to_have_url(re.compile(r"/assets/[^/]+/edit$"))
                page.reload()
                # Wait for the edit form's master data after the direct-route reload.
                expect(page.get_by_role("combobox", name="Kategori", exact=True)).to_be_enabled()
                serial = page.get_by_label("Nomor seri", exact=True)
                serial_value = "SIM-EDIT-" + suffix
                brand_value = "Simulasi pembaruan " + suffix
                serial.fill("")
                serial.press_sequentially(serial_value)
                expect(page.get_by_role("button", name="Simpan perubahan", exact=True)).to_be_enabled()
                save_route = "**/api/v1/assets/" + asset_id
                pending_save = []
                def hold_save(route):
                    if route.request.method == "PUT":
                        pending_save.append(route)
                    else:
                        route.continue_()
                page.route(save_route, hold_save)
                with page.expect_request(lambda r: r.method == "PUT" and r.url.endswith("/" + asset_id)):
                    page.get_by_role("button", name="Simpan perubahan", exact=True).click()
                expect(page.get_by_label("Merek", exact=True)).to_be_disabled()
                assert len(pending_save) == 1
                with page.expect_response(lambda r: r.request.method == "PUT" and r.url.endswith("/" + asset_id)) as updated:
                    pending_save.pop().continue_()
                page.unroute(save_route, hold_save)
                assert updated.value.ok, updated.value.text()
                expect(page.get_by_text("Perubahan tersimpan.", exact=True)).to_be_visible()
                page.get_by_label("Merek",exact=True).fill(brand_value)
                with page.expect_response(lambda r: r.request.method=="PUT" and "/api/v1/assets/" in r.url) as second_update:
                    page.get_by_role("button",name="Simpan perubahan",exact=True).click()
                assert second_update.value.ok,second_update.value.text()
                page.reload()
                expect(page.get_by_label("Nomor seri", exact=True)).to_have_value(serial_value)
                expect(page.get_by_label("Merek",exact=True)).to_have_value(brand_value)
                page.get_by_label("Model",exact=True).fill("Draf yang belum disimpan")
                page.get_by_role("navigation",name="Navigasi utama").get_by_role("button",name="Dashboard",exact=True).click()
                leave=page.get_by_role("dialog",name="Tinggalkan perubahan?",exact=True)
                expect(leave).to_be_visible()
                leave.get_by_role("button",name="Batal",exact=True).click()
                expect(page.get_by_label("Model",exact=True)).to_have_value("Draf yang belum disimpan")
                page.get_by_role("button",name="Batal",exact=True).click()
                leave.get_by_role("button",name="Buang perubahan dan lanjutkan",exact=True).click()
                page.get_by_role("button",name="Ubah data",exact=True).click()
                page.get_by_label("Model",exact=True).fill("Draf untuk uji tombol kembali")
                page.evaluate("history.back()")
                expect(leave).to_be_visible()
                leave.get_by_role("button",name="Batal",exact=True).click()
                expect(page).to_have_url(re.compile(r"/assets/[^/]+/edit$"))
                expect(page.get_by_label("Model",exact=True)).to_have_value("Draf untuk uji tombol kembali")
                page.get_by_role("button",name="Batal",exact=True).click()
                leave.get_by_role("button",name="Buang perubahan dan lanjutkan",exact=True).click()
                page.get_by_role("button",name="Ubah data",exact=True).click()
                photo_panel = page.locator(".asset-photos")
                png = page.screenshot(type="png")
                photo_panel.get_by_label('Foto JPEG/PNG, maksimal 8 MiB per file', exact=True).set_input_files([
                    {"name": "aset-a.png", "mimeType": "image/png", "buffer": png},
                    {"name": "aset-b.png", "mimeType": "image/png", "buffer": png},
                ])
                photo_panel.get_by_role("button", name="Unggah 2 foto", exact=True).click()
                expect(photo_panel.get_by_text("Foto tersimpan.", exact=True)).to_be_visible()
                expect(photo_panel.locator("li").filter(has_text=re.compile(r"aset-[ab]\.png"))).to_have_count(2)
                photo_panel.get_by_role("button",name="Buka foto aset-b.png",exact=True).click()
                gallery=page.get_by_role("dialog",name="Galeri foto bukti",exact=True)
                gallery.get_by_label("Pembesaran foto",exact=True).press("End")
                expect(gallery.get_by_text("300%",exact=True)).to_be_visible()
                page.screenshot(path=out / "asset-photo-zoom.png")
                gallery.get_by_role("button",name="Tutup",exact=True).click()
                second = photo_panel.locator("li").filter(has_text="aset-b.png")
                second.get_by_role("button", name="Jadikan utama").click()
                expect(second.get_by_text("Foto utama", exact=True)).to_be_visible()
                first = photo_panel.locator("li").filter(has_text="aset-a.png")
                first.get_by_role("button", name="Arsipkan").click()
                expect(first.get_by_text("Diarsipkan", exact=True)).to_be_visible()
                page.reload()
                expect(page.locator(".asset-photos li").filter(has_text="aset-b.png").get_by_text("Foto utama", exact=True)).to_be_visible()
                headers = {"Authorization": "Bearer " + page.evaluate("sessionStorage.getItem('wbl_token')")}
                photo_base = os.environ["WBL_LOCAL_TEST_URL"] + "/api/v1/assets/" + asset_id + "/photos"
                photo_list = page.request.get(photo_base, headers=headers).json()
                archived_photo = next(photo for photo in photo_list if photo["filename"] == "aset-a.png")
                assert archived_photo["archived"] is True
                private_file = page.request.get(photo_base + "/" + archived_photo["id"], headers=headers)
                assert private_file.ok and private_file.body() == png
                assert page.request.get(photo_base + "/" + archived_photo["id"]).status == 401
                page.screenshot(path=out / "asset-edit-page.png")
                financial = page.locator(".financial-correction")
                financial.get_by_label("Harga perolehan", exact=True).fill("7500000.00")
                page.get_by_role("button",name="Pindahkan aset",exact=True).click()
                expect(leave).to_contain_text("koreksi keuangan")
                leave.get_by_role("button",name="Batal",exact=True).click()
                expect(financial.get_by_label("Harga perolehan",exact=True)).to_have_value("7500000.00")
                financial.get_by_label("Tanggal perolehan", exact=True).fill("2026-01-15")
                financial.get_by_label("Masa manfaat (bulan)", exact=True).fill("48")
                financial.get_by_label("Nilai residu", exact=True).fill("0")
                financial.get_by_label("Alasan koreksi", exact=True).fill("Koreksi simulasi dari formulir browser")
                with page.expect_response(lambda r: r.request.method=="POST" and r.url.endswith("/financial-corrections")) as correction:
                    financial.get_by_role("button",name="Simpan koreksi berversi",exact=True).click()
                assert correction.value.ok, correction.value.text()
                expect(financial.get_by_text("Koreksi simulasi tersimpan sebagai versi baru.")).to_be_visible()
                page.reload()
                expect(page.locator(".financial-correction").get_by_label("Harga perolehan",exact=True)).to_have_value("7500000.00")
                page.get_by_role("button", name="Batal", exact=True).click()
                expect(page.get_by_role("navigation", name="Navigasi utama")).to_be_visible()
                for tab in ("Penyusutan", "Pemeliharaan", "Dokumen dan foto", "Stock opname", "Revaluasi", "Riwayat aktivitas"):
                    page.get_by_role("tab", name=tab, exact=True).click()
                    expect(page.get_by_role("tab", name=tab, exact=True)).to_have_attribute("aria-selected", "true")
                    if tab == "Penyusutan":
                        summary=page.get_by_role("region",name="Ringkasan keuangan aset",exact=True)
                        expect(summary.locator(".book-value-chart")).to_be_visible()
                        graph_period=summary.get_by_label("Periode pada grafik",exact=True)
                        graph_period.select_option(index=0)
                        expect(summary.locator(".book-value-readout")).to_contain_text(graph_period.input_value())
                        for width in (1366,768,390):
                            page.set_viewport_size({"width":width,"height":844 if width==390 else 768})
                            assert page.evaluate("document.documentElement.scrollWidth<=innerWidth"),("depreciation graph",width)
                            page.screenshot(path=out/("asset-depreciation-"+str(width)+".png"),animations="disabled")
                        page.set_viewport_size({"width":1366,"height":768})
                    if tab in ("Dokumen dan foto", "Stock opname", "Revaluasi"):
                        expect(page.get_by_role("region", name="Riwayat record aset").get_by_text("Halaman 1", exact=False)).to_be_visible()
                page.get_by_role("tab", name="Ringkasan", exact=True).click()
                expect(page.locator(".record-cover")).to_be_visible()
                for width in (1920, 1440, 1366, 1024, 768, 390):
                    page.set_viewport_size({"width":width,"height":844 if width==390 else 768})
                    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth"), ("asset detail",width)
                    page.screenshot(path=out / ("asset-detail-"+str(width)+".png"), animations="disabled")
            page.close()
    browser.close()
