"""Exercise a complete stocktake in a disposable local database and inspect operational layouts."""

import base64
import os
import re
import subprocess
from browser_engine import launch
from pathlib import Path
from urllib.parse import urlparse
from uuid import uuid4
from playwright.sync_api import sync_playwright, expect

base = os.environ["WBL_LOCAL_TEST_URL"]
if urlparse(base).hostname not in ("localhost", "127.0.0.1"):
    raise ValueError("Requires a local test server")
out = Path(__file__).resolve().parent / "screenshots"
with sync_playwright() as pw:
    browser = launch(pw)
    def login(role):
        page = browser.new_page(viewport={"width": 1366, "height": 768})
        page.goto(base)
        page.get_by_label("Email", exact=True).fill(role + "@demo.wbl.test")
        page.get_by_label("Kata sandi", exact=True).fill(
            "Demo" + role.title() + "!2026"
        )
        page.get_by_role("button", name="Masuk", exact=True).click()
        expect(page.get_by_role("heading", name="Ringkasan aset")).to_be_visible()
        api = pw.request.new_context(
            base_url=base + "/api/v1/",
            extra_http_headers={
                "Authorization": "Bearer "
                + page.evaluate("sessionStorage.getItem('wbl_token')")
            },
        )
        return page, api

    admin, api = login("admin")
    staff, field = login("staff")
    unit = api.get("master/units").json()[0]
    category = api.get("master/categories").json()[0]
    number = "OP-" + uuid4().hex[:9]

    def create(path, body):
        response = api.post(path, data=body)
        assert response.ok, response.text()
        return response.json()["id"]

    location = create("locations", {"name": number, "unit_id": unit["id"]})
    asset = {
        "name": "Meja pemeriksaan",
        "inventory_no": number,
        "category_id": category["id"],
        "unit_id": unit["id"],
        "location_id": location,
    }
    asset_id = create("assets", asset)

    def nav(page, name):
        page.get_by_role("navigation", name="Navigasi utama").get_by_role(
            "button", name=name, exact=True
        ).click()

    incident = create("reports", {"asset_id":asset_id, "location":number, "urgency":"tinggi",
                                   "incident_type":"loss", "description":"Meja belum ditemukan di " + number})
    accepted = api.post("reports/" + incident + "/review",data={"accept":True,"incident_type":"loss"})
    assert accepted.ok, accepted.text()
    admin.reload()
    nav(admin, "Laporan insiden")
    admin.get_by_role("row").filter(has_text="Meja belum ditemukan di " + number).get_by_role("button",name="Ajukan disposal").click()
    expect(admin.get_by_label("Uraian",exact=True)).to_have_value("Meja belum ditemukan di " + number)
    expect(admin.get_by_role("combobox",name="Laporan kehilangan",exact=True)).to_have_value(incident)
    expect(admin.get_by_role("combobox",name="Alasan",exact=True)).to_have_value("hilang")
    additional_name="Petugas tambahan "+number
    additional=create("admin/users",{"name":additional_name,"email":number.lower()+"@demo.wbl.test","password":uuid4().hex+"!","role":"staff"})

    def choose_combo(container, label, name):
        container.get_by_role("combobox", name=label, exact=True).fill(name)
        # Base UI renders options in a portal outside the form or region.
        admin.get_by_role("option", name=name, exact=True).click()

    def open_additional_scopes():
        nav(admin, "Pengguna")
        users = admin.get_by_role("region", name="Pengguna dan akses", exact=True)
        users.get_by_label("Cari", exact=True).fill(additional_name)
        user_row = users.get_by_role("row").filter(
            has=admin.get_by_text(additional_name, exact=True)
        )
        user_row.locator("summary").filter(has_text="Kelola akun").click()
        user_row.get_by_role("button", name="Cakupan unit dan departemen", exact=True).click()
        editor = admin.get_by_role("region", name="Cakupan akses pengguna", exact=True)
        expect(editor.get_by_role("heading", name="Berikan atau perbarui cakupan", exact=True)).to_be_visible()
        return editor

    scope_path = "admin/users/" + additional + "/access-scopes"
    scope_response = api.get(scope_path)
    assert scope_response.ok, scope_response.text()
    initial_scopes = scope_response.json()
    assert initial_scopes["items"] == [], initial_scopes
    scope_pairs = [(business_unit, department)
                   for business_unit in initial_scopes["units"]
                   for department in initial_scopes["departments"]
                   if department["unit_id"] in (None, business_unit["id"])]
    assert scope_pairs, "Browser fixtures require a department and a compatible business unit"
    scope_unit, scope_department = scope_pairs[0]
    scope_editor = open_additional_scopes()
    choose_combo(scope_editor, "Unit bisnis", scope_unit["name"])
    choose_combo(scope_editor, "Departemen", scope_department["name"])
    scope_editor.get_by_role("checkbox", name="Mengubah data operasional, menambah aset dan memproses mutasi", exact=True).check()
    scope_reason = "SIMULASI penugasan unit dan departemen " + number
    scope_editor.get_by_label("Alasan pemberian cakupan", exact=True).fill(scope_reason)
    with admin.expect_response(lambda response: response.request.method == "POST" and response.url.endswith("/" + scope_path)) as scope_saved:
        scope_editor.get_by_role("button", name="Simpan cakupan", exact=True).click()
    assert scope_saved.value.ok, scope_saved.value.text()
    expect(scope_editor.get_by_role("status")).to_have_text("Cakupan tersimpan.")
    admin.reload()
    scope_editor = open_additional_scopes()
    grant_row = scope_editor.get_by_role("listitem").filter(has=admin.get_by_text(scope_reason, exact=True))
    expect(grant_row).to_have_count(1)
    expect(grant_row).to_contain_text(scope_unit["name"] + " · " + scope_department["name"])
    expect(grant_row).to_contain_text("Mengubah data operasional dan memproses mutasi")
    persisted_scopes = api.get(scope_path)
    assert persisted_scopes.ok, persisted_scopes.text()
    ledger = persisted_scopes.json()
    assert ledger["revision"] == initial_scopes["revision"] + 1, ledger
    assert len(ledger["items"]) == 1, ledger
    grant = ledger["items"][0]
    assert grant["unit_id"] == scope_unit["id"] and grant["department_id"] == scope_department["id"], grant
    assert set(grant["capabilities"]) == {"asset_read", "asset_write"}, grant
    assert grant["reason"] == scope_reason and grant["revoked_at"] is None, grant
    assert grant["granted_by"] and grant["granted_at"], grant
    admin.screenshot(path=out / "user-access-scope-persisted.png", animations="disabled")
    scope_editor.get_by_role("button", name="Kembali ke daftar pengguna", exact=True).click()
    print("Cakupan unit/departemen staf tambahan dan ledger izin tersimpan lulus.", flush=True)
    nav(admin, "Stock opname")
    admin.get_by_role("button", name="Buat sesi").click()
    admin.get_by_label("Nama sesi").fill(number)
    admin.get_by_label("Unit bisnis", exact=True).select_option(unit["id"])
    admin.get_by_label("Lokasi dan turunannya").select_option(location)
    admin.get_by_label("Petugas", exact=True).select_option(
        field.get("auth/me").json()["ID"]
    )
    admin.get_by_label("Tanggal mulai").fill("2026-12-01")
    admin.get_by_label("Target selesai").fill("2026-12-31")
    with admin.expect_response(
        lambda r: (
            r.url.endswith("/verification/sessions") and r.request.method == "POST"
        )
    ) as response:
        admin.get_by_role("button", name="Mulai pemeriksaan").click()
    assert response.value.ok, response.value.text()
    session = response.value.json()["id"]
    assert response.value.json()["expected"] == 1
    team_panel=admin.get_by_role("region",name="Tim stock opname",exact=True)
    team_panel.get_by_role("button",name="Tambah petugas",exact=True).click()
    assignment_dialog=admin.get_by_role("dialog",name="Tambah petugas stock opname",exact=True)
    assignment_dialog.get_by_role("combobox",name="Petugas tambahan",exact=True).fill(additional_name)
    admin.get_by_role("option",name=additional_name,exact=True).click()
    assignment_dialog.get_by_label("Alasan penugasan",exact=True).fill("Pemeriksaan tambahan pada area simulasi")
    with admin.expect_response(lambda response: response.request.method=="POST" and response.url.endswith("/assignments")) as assigned:
        assignment_dialog.get_by_role("button",name="Simpan penugasan",exact=True).click()
    assert assigned.value.ok,assigned.value.text()
    expect(team_panel.get_by_text(additional_name,exact=True)).to_be_visible()
    create("assets", {**asset, "inventory_no": number + "-late"})
    assert len(api.get("verification/sessions/" + session).json()["items"]) == 1
    nav(staff, "Stock opname")
    staff.get_by_role("button", name=number, exact=True).click()
    inventory_input = staff.get_by_label("Nomor inventaris atau isi QR")
    staff.evaluate("""() => { navigator.mediaDevices.getUserMedia = async () => {
        throw new DOMException('Denied', 'NotAllowedError');
    }}""")
    staff.get_by_role("button", name="Pindai QR").click()
    expect(staff.get_by_text("Kamera tidak tersedia.", exact=False)).to_be_visible()
    inventory_input.fill(number)
    inventory_input.fill("")
    qr_image = subprocess.check_output(
        ["node", "-e", "require('qrcode').toDataURL(process.argv[1],{width:320}).then(console.log)", "WBL-ASSET:" + number],
        cwd=out.parents[1] / "apps/workspace", text=True,
    ).strip()
    staff.bring_to_front()
    staff.evaluate("""async (url) => {
        const image = new Image(); image.src = url; await image.decode();
        const canvas = document.createElement('canvas');
        canvas.width = canvas.height = 320;
        canvas.setAttribute('aria-hidden','true');
        Object.assign(canvas.style,{position:'fixed',top:'0',right:'0',width:'2px',height:'2px',zIndex:'9999',pointerEvents:'none'});
        document.body.append(canvas);
        const context = canvas.getContext('2d');
        navigator.mediaDevices.getUserMedia = async () => {
            context.drawImage(image,0,0);
            const stream = canvas.captureStream(10);
            window.testCameraTrack = stream.getVideoTracks()[0];
            let frame=0;
            const timer = setInterval(() => {
                if (window.testCameraTrack.readyState === 'ended') { clearInterval(timer); canvas.remove(); return; }
                context.drawImage(image,0,0);
                context.fillStyle=(frame++ % 2)?'#000000':'#ffffff';
                context.fillRect(0,0,2,2);
                window.testCameraTrack.requestFrame?.();
            },100);
            return stream;
        };
    }""", qr_image)
    staff.get_by_role("button", name="Pindai QR").click()
    staff.wait_for_function("""() => window.testCameraTrack && (
        window.testCameraTrack.readyState === 'ended' ||
        [...document.querySelectorAll('video')].some(video => video.readyState >= 2 && video.videoWidth > 0))""")
    expect(inventory_input).to_have_value(number)
    staff.wait_for_function("window.testCameraTrack.readyState === 'ended'")
    staff.get_by_label("Hasil", exact=True).select_option("location")
    staff.get_by_label("Lokasi aktual").fill("Ruang arsip")
    staff.get_by_label("Catatan", exact=True).fill("Meja ditemukan di ruang arsip.")
    with staff.expect_response(lambda r: r.url.endswith("/observation")) as observation:
        staff.get_by_role("button", name="Simpan hasil").click()
    assert observation.value.ok, observation.value.text()
    staff.get_by_role("button",name="Riwayat hasil",exact=True).click()
    staff.get_by_text("Lihat titik aset saat ini", exact=True).click()
    expect(staff.get_by_role("region", name="Koordinat aset", exact=True).get_by_text("Hierarki lokasi", exact=True)).to_be_visible()
    history_panel=staff.get_by_role("region",name="Histori observasi",exact=True)
    expect(history_panel.locator('[data-slot="timeline-title"]').first).to_contain_text("Versi 1")
    staff.locator(".verification-detail").get_by_role("button",name=number,exact=True).click()
    staff.get_by_label("Catatan",exact=True).fill("Lokasi diperiksa ulang bersama petugas tambahan.")
    with staff.expect_response(lambda response: response.url.endswith("/observation")) as revised_observation:
        staff.get_by_role("button",name="Simpan hasil",exact=True).click()
    assert revised_observation.value.ok,revised_observation.value.text()
    expect(history_panel.locator('[data-slot="timeline-title"]').first).to_contain_text("Versi 2")
    staff.screenshot(path=out/"stocktake-observation-history.png",animations="disabled")
    staff.get_by_role("button",name="Tambah foto",exact=True).click()
    sample = base64.b64decode(qr_image.split(",",1)[1])
    field_file = {"name":"pemeriksaan.png","mimeType":"image/png","buffer":sample}
    gallery_asset=create("assets",{**asset,"inventory_no":number+"-gallery","name":"Pompa simulasi foto privat"})
    gallery_path="assets/"+gallery_asset+"/photos"
    gallery_upload={"file":field_file,"caption":"Bukti simulasi unggahan","request_key":str(uuid4())}
    first_upload=field.post(gallery_path,multipart=gallery_upload)
    assert first_upload.status==201,first_upload.text()
    retry_upload=field.post(gallery_path,multipart=gallery_upload)
    assert retry_upload.status==200 and retry_upload.json()["id"]==first_upload.json()["id"],retry_upload.text()
    conflict_upload=field.post(gallery_path,multipart={**gallery_upload,"caption":"Keterangan berbeda"})
    assert conflict_upload.status==409,conflict_upload.text()
    photos=field.get(gallery_path).json()
    assert len(photos)==1 and photos[0]["uploaded_by"]
    assert field.get(gallery_path+"/"+photos[0]["id"]).body()==sample
    staff.get_by_label("Foto pemeriksaan").set_input_files(field_file)
    staff.get_by_role("button",name="Simpan foto").click()
    expect(staff.get_by_role("button",name="Lihat 1 foto")).to_be_visible()
    item = field.get("verification/sessions/"+session).json()["items"][0]["id"]
    photo_path = "verification/items/"+item+"/photos"
    photos = field.get(photo_path).json()
    stored = photo_path+"/"+photos[0]["id"]
    assert api.get(stored).body() == sample
    assert api.post(photo_path,multipart={"file":field_file}).status == 403
    assert field.post(photo_path,multipart={"file":field_file}).status == 200
    assert len(field.get(photo_path).json()) == 1
    staff.get_by_role("button", name="Ajukan tinjauan").click()
    expect(staff.get_by_text("Menunggu tinjauan", exact=True).first).to_be_visible()
    assert field.post(photo_path,multipart={"file":field_file}).status == 403
    admin.reload()
    nav(admin, "Stock opname")
    admin.get_by_role("button", name=number, exact=True).click()
    admin.get_by_label("Catatan tinjauan").fill(
        "Selisih lokasi ditinjau. Perlu mutasi terpisah."
    )
    admin.get_by_role("button", name="Tutup sesi").click()
    expect(admin.get_by_text("Selesai", exact=True).first).to_be_visible()
    assert (
        api.get("verification/sessions/" + session).json()["items"][0][
            "expected_location"
        ]
        == number
    )
    admin.locator(".verification-detail").scroll_into_view_if_needed()
    admin.screenshot(path=out / "stock-opname.png")
    for caption,signature in [("Unduh Excel",b"PK"),("Unduh PDF",b"%PDF-")]:
        with admin.expect_download() as report:
            admin.locator(".verification-detail").get_by_role("button",name=caption).click()
        assert report.value.path().read_bytes().startswith(signature)
    print("Stock opname: snapshot, penugasan, selisih, dan tinjauan lulus.", flush=True)
    target_name=number+"-rekonsiliasi"
    target_location=create("locations",{"name":target_name,"unit_id":unit["id"]})
    staff.reload()
    nav(staff,"Stock opname")
    staff.get_by_role("button",name=number,exact=True).click()
    reconciliation=staff.get_by_role("region",name="Rekonsiliasi stock opname",exact=True)
    reconciliation.get_by_role("combobox",name="Hasil pemeriksaan aset",exact=True).fill(number)
    staff.get_by_role("option",name=number+" · Meja pemeriksaan",exact=True).click()
    reconciliation.get_by_role("combobox",name="Lokasi tujuan",exact=True).fill(target_name)
    staff.get_by_role("option",name=target_name,exact=True).click()
    reconciliation.get_by_label("Alasan koreksi",exact=True).fill("Lokasi dikonfirmasi melalui hasil dan foto pemeriksaan")
    with staff.expect_response(lambda response: response.request.method=="POST" and response.url.endswith("/reconciliations")) as proposed:
        reconciliation.get_by_role("button",name="Ajukan koreksi master",exact=True).click()
    assert proposed.value.status==201,proposed.value.text()
    reconciliation_id=proposed.value.json()["id"]
    assert api.get("assets",params={"q":number,"location_id":target_location}).json()["total"]==0
    assert field.post("verification/reconciliations/"+reconciliation_id+"/decision",data={"action":"approve","note":"Mencoba menyetujui pengajuan sendiri"}).status==403
    admin_reconciliation=admin.get_by_role("region",name="Rekonsiliasi stock opname",exact=True)
    admin_reconciliation.get_by_role("button",name="Muat ulang rekonsiliasi",exact=True).click()
    admin_reconciliation.get_by_role("button",name="Setujui koreksi",exact=True).click()
    decision_dialog=admin.get_by_role("dialog",name="Setujui koreksi master aset?",exact=True)
    decision_dialog.get_by_label("Alasan keputusan",exact=True).fill("Bukti dan lokasi diperiksa secara independen")
    with admin.expect_response(lambda response: response.request.method=="POST" and response.url.endswith("/decision")) as applied:
        decision_dialog.get_by_role("button",name="Setujui dan terapkan koreksi",exact=True).click()
    assert applied.value.ok,applied.value.text()
    reviewed_row = admin_reconciliation.get_by_role("row").filter(
        has=admin.get_by_text(number, exact=True)
    )
    expect(reviewed_row.get_by_role("cell", name=re.compile("^Disetujui(?: |$)"))).to_be_visible()
    assert api.get("assets",params={"q":number,"location_id":target_location}).json()["total"]==1
    assert api.get("verification/sessions/"+session).json()["items"][0]["expected_location"]==number
    assert api.get("assets/"+asset_id+"/transfers").json()[0]["to"]==target_name
    admin.screenshot(path=out/"stocktake-reconciliation-approved.png",animations="disabled")
    print("Rekonsiliasi dengan bukti, penolakan akses staf dan riwayat mutasi lulus.",flush=True)
    nav(admin,"Legalitas")
    admin.get_by_role("button",name="Tambah berkas").click()
    property_asset=api.get("assets",params={"kind":"property"}).json()["items"][0]
    admin.get_by_label("Cari properti").fill(property_asset["inventory_no"])
    admin.get_by_label("Properti",exact=True).select_option(property_asset["id"])
    legal=api.get("legal").json()
    admin.get_by_label("Jenis legalitas",exact=True).select_option(legal["types"][0]["id"])
    admin.get_by_label("Tahap awal").select_option(legal["stages"][0]["id"])
    admin.get_by_label("Penanggung jawab",exact=True).select_option(field.get("auth/me").json()["ID"])
    admin.get_by_label("Tanggal pengurusan").fill("2026-12-01")
    admin.get_by_label("Nomor dokumen").fill(number)
    with admin.expect_response(lambda r:r.url.endswith("/legal") and r.request.method=="POST") as created:
        admin.get_by_role("button",name="Simpan berkas").click()
    assert created.value.ok,created.value.text()
    record=created.value.json()
    with admin.expect_response(lambda r:r.url.endswith("/versions") and r.request.method=="POST") as version:
        admin.get_by_label("Unggah versi dokumen").set_input_files({"name":"legal-demo.pdf","mimeType":"application/pdf","buffer":b"%PDF-1.4\n%%EOF\n"})
    assert version.value.ok,version.value.text()
    assert field.get("documents/"+record["document"]+"/file").status==404
    admin.get_by_role("button",name="Perbarui tahap").click()
    dialog=admin.get_by_role("dialog")
    dialog.get_by_role("combobox").click()
    admin.get_by_role("option",name=legal["stages"][1]["name"],exact=True).click()
    dialog.get_by_label("Catatan pengurusan").fill("Dokumen simulasi diperiksa.")
    with admin.expect_response(lambda r:r.url.endswith("/stage")) as changed:
        dialog.get_by_role("button",name="Catat perubahan").click()
    assert changed.value.ok,changed.value.text()
    expect(admin.get_by_text("Dokumen simulasi diperiksa.",exact=True)).to_be_visible()
    admin.locator(".verification-detail").scroll_into_view_if_needed()
    admin.screenshot(path=out/"detail-legalitas.png")

    amendments_path = "legal/" + record["id"] + "/amendments"
    original_response = api.get(amendments_path)
    assert original_response.ok, original_response.text()
    original_legal = original_response.json()
    amendments = admin.get_by_role("region", name="Perubahan legalitas", exact=True)
    amendments.get_by_role("button", name="Ubah data legalitas", exact=True).click()
    amended_reference = number + "-amended"
    amendment_reason = "SIMULASI koreksi nomor berdasarkan dokumen asli " + number
    amendments.get_by_label("Nomor dokumen", exact=True).fill(amended_reference)
    amendments.get_by_role("button", name="Simpan perubahan", exact=True).click()
    expect(amendments.get_by_text("Isi alasan perubahan.", exact=True)).to_be_visible()
    amendments.get_by_label("Alasan perubahan (wajib)", exact=True).fill(amendment_reason)
    with admin.expect_response(lambda response: response.request.method == "POST" and response.url.endswith("/" + amendments_path)) as amended:
        amendments.get_by_role("button", name="Simpan perubahan", exact=True).click()
    assert amended.value.ok, amended.value.text()
    expect(amendments.get_by_text("Perubahan legalitas tersimpan.", exact=True)).to_be_visible()
    expect(amendments.get_by_text(amendment_reason, exact=True)).to_be_visible()
    amendments.get_by_role("button", name="Perpanjang legalitas", exact=True).click()
    expect(amendments.get_by_label("Nomor dokumen", exact=True)).to_have_value(amended_reference)
    amendments.get_by_label("Tanggal terbit", exact=True).fill("2031-01-01")
    amendments.get_by_label("Masa berlaku", exact=True).fill("2032-01-01")
    renewal_reason = "SIMULASI perpanjangan berdasarkan dokumen terbaru " + number
    amendments.get_by_label("Alasan perpanjangan (wajib)", exact=True).fill(renewal_reason)
    with admin.expect_response(lambda response: response.request.method == "POST" and response.url.endswith("/" + amendments_path)) as renewed:
        amendments.get_by_role("button", name="Simpan perpanjangan", exact=True).click()
    assert renewed.value.ok, renewed.value.text()
    expect(amendments.get_by_text(renewal_reason, exact=True)).to_be_visible()
    admin.reload()
    nav(admin, "Legalitas")
    legal_register = admin.get_by_role("region", name="Pengurusan properti", exact=True)
    legal_register.get_by_label("Cari", exact=True).fill(amended_reference)
    legal_register.get_by_role("button", name=property_asset["name"] + " · " + property_asset["inventory_no"], exact=True).click()
    amendments = admin.get_by_role("region", name="Perubahan legalitas", exact=True)
    expect(amendments.get_by_text(amendment_reason, exact=True)).to_be_visible()
    expect(amendments.get_by_text(renewal_reason, exact=True)).to_be_visible()
    amendments.locator("summary").filter(has_text="Data awal yang dipertahankan").click()
    expect(amendments.locator("details").get_by_text(number, exact=True)).to_be_visible()
    amendments.get_by_role("button", name="Ubah data legalitas", exact=True).click()
    expect(amendments.get_by_label("Nomor dokumen", exact=True)).to_have_value(amended_reference)
    expect(amendments.get_by_label("Tanggal terbit", exact=True)).to_have_value("2031-01-01")
    expect(amendments.get_by_label("Masa berlaku", exact=True)).to_have_value("2032-01-01")
    amendments.get_by_role("button", name="Batal", exact=True).click()
    persisted_legal_response = api.get(amendments_path)
    assert persisted_legal_response.ok, persisted_legal_response.text()
    persisted_legal = persisted_legal_response.json()
    assert persisted_legal["original"] == original_legal["original"], persisted_legal
    assert persisted_legal["revision"] == original_legal["revision"] + 2, persisted_legal
    assert len(persisted_legal["history"]) == len(original_legal["history"]) + 2, persisted_legal
    renewal, amendment = persisted_legal["history"][:2]
    assert amendment["kind"] == "amendment" and amendment["reason"] == amendment_reason, amendment
    assert amendment["before"]["reference"] == number and amendment["after"]["reference"] == amended_reference, amendment
    assert renewal["kind"] == "renewal" and renewal["reason"] == renewal_reason, renewal
    assert renewal["before"] == amendment["after"], renewal
    assert renewal["after"]["issued_on"] == "2031-01-01" and renewal["after"]["expires_on"] == "2032-01-01", renewal
    assert persisted_legal["current"]["reference"] == amended_reference, persisted_legal
    admin.screenshot(path=out / "legal-amendment-renewal-persisted.png", animations="disabled")
    print("Koreksi beralasan, perpanjangan dan riwayat legalitas setelah reload lulus.", flush=True)
    # A rejected bulk request must leave no partial draft for its unaffected member.
    candidate=api.get("assets",params={"q":number}).json()["items"]
    ids=[row["id"] for row in candidate if row["inventory_no"] in (number,number+"-late")]
    assert len(ids)==2
    grouped=field.post("disposals/groups",data={"assets":ids})
    assert grouped.status==201,grouped.text()
    group_rows=field.get("disposals",params={"q":grouped.json()["number"]}).json()["items"]
    assert len(group_rows)==2
    assert api.get("disposals",params={"q":grouped.json()["number"]}).json()["items"]==[]
    detail=field.get("disposals/"+group_rows[0]["id"]).json()
    assert detail["group"]["total"]==2 and detail["group"]["completed"]==0
    nav(staff,"Disposal")
    disposal_register=staff.get_by_role("region",name="Riwayat pengajuan",exact=True)
    disposal_register.locator(".enterprise-toolbar input[type=search]").fill(grouped.json()["number"])
    expect(disposal_register.locator("tbody tr")).to_have_count(2)
    disposal_register.locator("tbody tr").first.get_by_role("button",name="Buka pengajuan",exact=False).click()
    staff.get_by_role("button",name="Buka kelompok",exact=True).click()
    group_panel=staff.get_by_role("region",name="Detail kelompok disposal",exact=True)
    expect(group_panel.locator("tbody tr")).to_have_count(2)
    expect(group_panel.get_by_text("0 dari 2 aset terlihat selesai",exact=True)).to_be_visible()
    for width in (1366,768,390):
        staff.set_viewport_size({"width":width,"height":844 if width==390 else 768})
        assert staff.evaluate("document.documentElement.scrollWidth<=innerWidth"),("disposal group",width)
        staff.screenshot(path=out/("disposal-group-"+str(width)+".png"),animations="disabled")
    staff.set_viewport_size({"width":1366,"height":768})
    group_panel.get_by_role("button",name="Buka pengajuan "+group_rows[0]["inventory_no"],exact=True).click()
    expect(staff.get_by_role("region",name="Detail pengajuan",exact=True)).to_contain_text(group_rows[0]["inventory_no"])
    staff.get_by_role("button",name="Buka kelompok",exact=True).click()
    group_panel.get_by_role("button",name="Kembali ke pengajuan",exact=True).click()
    expect(staff.get_by_role("region",name="Detail pengajuan",exact=True)).to_be_visible()
    third=create("assets",{**asset,"inventory_no":number+"-third"})
    assert field.post("disposals/groups",data={"assets":[ids[0],third]}).status==409
    assert field.post("disposals",data={"asset_id":third,"reason":"lainnya","draft":True}).status==201
    assert field.get("admin/responsibilities").status==403
    assert field.get("dashboard").json().get("book_value") is None
    print("Dua aset satu pengajuan, konflik atomik, pemisahan draf dan data keuangan lulus.",flush=True)
    pages = {
        "Hak akses":"hak-akses",
        "Legalitas":"legalitas",
        "Dashboard": "dashboard-operasional",
        "Inventaris": "inventaris-operasional",
        "Tanah dan bangunan": "properti",
        "Kendaraan": "kendaraan",
        "Lokasi aset": "pemetaan",
        "Perawatan": "perawatan",
        "Laporan insiden": "insiden",
        "Penyusutan": "penyusutan",
        "Revaluasi": "revaluasi",
        "Dokumen": "dokumen",
        "Notifikasi": "notifikasi",
        "Pengguna": "pengguna",
        "Riwayat aktivitas": "audit",
        "Disposal": "disposal",
        "Stock opname": "stock-opname-register",
    }
    for name, file in pages.items():
        admin.set_viewport_size({"width": 1366, "height": 768})
        nav(admin, name)
        expect(admin.locator("main h1")).to_have_text(
            "Ringkasan aset" if name == "Dashboard" else name
        )
        admin.evaluate("document.fonts.ready")
        admin.evaluate("window.scrollTo(0,0)")
        for width in [1920, 1440, 1366, 1024, 768, 390]:
            admin.set_viewport_size(
                {"width": width, "height": 844 if width == 390 else 768}
            )
            assert admin.evaluate("document.documentElement.scrollWidth<=innerWidth"), (
                name,
                width,
                admin.evaluate("document.documentElement.scrollWidth"),
            )
            if width == 1366:
                admin.screenshot(path=out / (file + ".png"), animations="disabled")
            if width == 390 and name == "Stock opname":
                admin.screenshot(path=out / "stock-opname-mobile.png")
    admin.set_viewport_size({"width": 1366, "height": 768})
    nav(admin, "Lokasi aset")
    admin.get_by_role("button", name="Daftar koordinat", exact=True).click()
    coordinates = admin.get_by_role("region", name="Pemetaan koordinat lokasi")
    coordinates.locator("aside button").filter(has_text="Simulasi titik uji").first.click()
    coordinates.get_by_label("Latitude", exact=True).fill("-1.2345")
    coordinates.get_by_label("Longitude", exact=True).fill("116.8001")
    coordinates.get_by_label("Alasan perubahan").fill("Simulasi pembaruan koordinat dari browser")
    with admin.expect_response(lambda response: response.request.method == "PATCH" and "/coordinates" in response.url) as coordinate_saved:
        coordinates.get_by_role("button", name="Simpan koordinat", exact=True).click()
    assert coordinate_saved.value.ok, coordinate_saved.value.text()
    expect(coordinates.get_by_role("link", name="Buka Google Maps")).to_have_attribute("href", re.compile(r"query=-1\.2345(?:000)?%2C116\.8001(?:000)?$"))
    admin.evaluate("() => { navigator.geolocation.getCurrentPosition = (success, failure) => failure({code:1}); }")
    coordinates.get_by_role("button", name="Gunakan lokasi perangkat", exact=True).click()
    expect(coordinates.get_by_text("Lokasi perangkat tidak diperoleh.", exact=False)).to_be_visible()
    admin.screenshot(path=out / "location-coordinates.png")

    admin.get_by_role("button", name="Hierarki", exact=True).click()
    admin.get_by_role("button", name="Tambah lokasi", exact=True).click()
    metadata_form = admin.get_by_role("form", name="Tambah lokasi", exact=True)
    metadata_name = "SIMULASI metadata " + number
    metadata_fields = {
        "Kode lokasi": number + "-meta",
        "Nama lokasi (wajib)": metadata_name,
        "Jenis lokasi": "Ruang arsip",
        "Alamat": "SIMULASI alamat ruang arsip " + number,
        "Catatan lokasi": "SIMULASI penyimpanan dokumen operasional",
        "Latitude (−90 sampai 90)": "-1.2356",
        "Longitude (−180 sampai 180)": "116.8012",
        "Sumber koordinat": "SIMULASI survei browser",
        "Akurasi pengukuran (meter)": "4.5",
        "Tanggal dan waktu pengukuran": "2026-12-01T09:30",
    }
    for label, value in metadata_fields.items():
        metadata_form.get_by_label(label, exact=True).fill(value)
    choose_combo(metadata_form, "Unit bisnis (wajib)", scope_unit["name"])
    choose_combo(metadata_form, "Departemen", scope_department["name"])
    metadata_reason = "SIMULASI pencatatan lokasi dan hasil pengukuran " + number
    metadata_form.get_by_label("Alasan pencatatan atau perubahan (wajib)", exact=True).fill(metadata_reason)
    with admin.expect_response(lambda response: response.request.method == "POST" and response.url.endswith("/locations/metadata")) as metadata_created:
        admin.get_by_role("button", name="Simpan lokasi", exact=True).click()
    assert metadata_created.value.status == 201, metadata_created.value.text()
    metadata_id = metadata_created.value.json()["id"]
    mapped_asset = create("assets", {
        **asset,
        "name": "SIMULASI titik aset " + number,
        "inventory_no": number + "-point",
        "unit_id": scope_unit["id"],
        "location_id": metadata_id,
    })
    admin.goto(base + "/assets/" + mapped_asset)
    admin.get_by_role("tab", name="Lokasi dan mutasi", exact=True).click()
    point = admin.get_by_role("region", name="Koordinat aset", exact=True)
    expect(point.get_by_text("Diwarisi dari " + metadata_name, exact=True)).to_be_visible()
    point.get_by_label("Latitude aset").fill("-1.2357")
    point.get_by_label("Longitude aset").fill("116.8013")
    point.get_by_label("Alasan perubahan").fill("SIMULASI pengukuran titik aset")
    point.get_by_role("button", name="Simpan koordinat aset").click()
    expect(point.get_by_text("Dicatat langsung pada aset", exact=True)).to_be_visible()
    admin.reload()
    admin.get_by_role("tab", name="Lokasi dan mutasi", exact=True).click()
    expect(point.get_by_role("link", name="Buka Google Maps")).to_have_attribute("href", re.compile(r"query=-1\.2357%2C116\.8013$"))
    for width in (1366, 390):
        admin.set_viewport_size({"width": width, "height": 844})
        assert admin.evaluate("document.documentElement.scrollWidth<=innerWidth"), width
        point.screenshot(path=out / f"asset-coordinate-{width}.png")
    admin.get_by_role("button", name="Pindahkan aset", exact=True).click()
    transfer = admin.get_by_role("dialog", name="Pindahkan aset")
    transfer.get_by_text("Lihat titik aset saat ini", exact=True).click()
    expect(transfer.get_by_role("link", name="Buka Google Maps")).to_have_attribute("href", re.compile(r"query=-1\.2357%2C116\.8013$"))
    transfer.get_by_role("button", name="Batal", exact=True).click()
    point.get_by_label("Alasan perubahan").fill("SIMULASI kembali ke titik lokasi")
    point.get_by_role("button", name="Lepas titik aset").click()
    expect(point.get_by_text("Diwarisi dari " + metadata_name, exact=True)).to_be_visible()
    admin.set_viewport_size({"width": 1366, "height": 768})
    nav(admin, "Lokasi aset")
    admin.get_by_role("button", name="Hierarki", exact=True).click()
    admin.get_by_label("Cari unit atau lokasi", exact=True).fill(metadata_name)
    admin.locator(".location-browser").get_by_role("button", name=re.compile("^" + re.escape(metadata_name) + r"\s*\d+$")).click()
    admin.get_by_role("button", name="Ubah metadata lokasi", exact=True).click()
    metadata_form = admin.get_by_role("form", name="Edit metadata lokasi", exact=True)
    expect(metadata_form.get_by_label("Nama lokasi (wajib)", exact=True)).to_have_value(metadata_name)

    def reopen_metadata():
        admin.reload()
        nav(admin, "Lokasi aset")
        admin.get_by_label("Cari unit atau lokasi", exact=True).fill(metadata_name)
        # The tree button includes the asset count after its location name.
        admin.locator(".location-browser").get_by_role("button", name=re.compile("^" + re.escape(metadata_name) + r"\s*\d+$")).click()
        admin.get_by_role("button", name="Ubah metadata lokasi", exact=True).click()
        form = admin.get_by_role("form", name="Edit metadata lokasi", exact=True)
        expect(form.get_by_label("Nama lokasi (wajib)", exact=True)).to_have_value(metadata_name)
        return form

    metadata_form = reopen_metadata()
    for label, value in metadata_fields.items():
        field_input = metadata_form.get_by_label(label, exact=True)
        if label in ("Latitude (−90 sampai 90)", "Longitude (−180 sampai 180)", "Akurasi pengukuran (meter)"):
            expect(field_input).to_have_value(re.compile(r"^" + re.escape(value) + r"0*$"))
        elif label == "Tanggal dan waktu pengukuran":
            expect(field_input).to_have_value(re.compile(r"^2026-12-01T09:30(?::00(?:\.000)?)?$"))
        else:
            expect(field_input).to_have_value(value)
    expect(metadata_form.get_by_role("combobox", name="Unit bisnis (wajib)", exact=True)).to_have_value(scope_unit["name"])
    expect(metadata_form.get_by_role("combobox", name="Departemen", exact=True)).to_have_value(scope_department["name"])
    revised_notes = "SIMULASI lokasi diperiksa ulang setelah reload " + number
    metadata_form.get_by_label("Catatan lokasi", exact=True).fill(revised_notes)
    edit_reason = "SIMULASI pembaruan catatan setelah pemeriksaan " + number
    metadata_form.get_by_label("Alasan pencatatan atau perubahan (wajib)", exact=True).fill(edit_reason)
    with admin.expect_response(lambda response: response.request.method == "PUT" and response.url.endswith("/locations/" + metadata_id + "/metadata")) as metadata_updated:
        metadata_form.get_by_role("button", name="Simpan lokasi", exact=True).click()
    assert metadata_updated.value.ok, metadata_updated.value.text()
    expect(metadata_form.get_by_text("Lokasi tersimpan beserta riwayat perubahan.", exact=True)).to_be_visible()
    metadata_form = reopen_metadata()
    expect(metadata_form.get_by_label("Catatan lokasi", exact=True)).to_have_value(revised_notes)
    metadata_history = api.get("locations/" + metadata_id + "/metadata/history")
    assert metadata_history.ok, metadata_history.text()
    history = metadata_history.json()["items"]
    assert len(history) == 2, history
    assert history[0]["reason"] == edit_reason and history[1]["reason"] == metadata_reason, history
    assert history[0]["before_values"]["notes"] == metadata_fields["Catatan lokasi"], history
    assert history[0]["after_values"]["notes"] == revised_notes, history
    assert history[0]["after_values"]["department_id"] == scope_department["id"], history
    admin.screenshot(path=out / "location-metadata-persisted.png", animations="disabled")
    admin.get_by_role("button", name="Kembali ke daftar lokasi", exact=True).click()
    print("Metadata, koordinat dan catatan lokasi tersimpan dengan riwayat setelah reload lulus.", flush=True)
    nav(admin, "Perawatan")
    admin.get_by_role("tab",name="Kalender",exact=True).click()
    schedule = admin.get_by_role("region", name="Kalender pemeliharaan")
    expect(schedule.get_by_role("heading", name="Kalender pemeliharaan", exact=True)).to_be_visible()
    schedule.get_by_role("button", name="Agenda", exact=True).click()
    expect(schedule.locator(".fc-list")).to_be_visible()
    admin.screenshot(path=out / "maintenance-calendar.png")
    admin.get_by_role("tab",name="Riwayat pekerjaan",exact=True).click()

    register=admin.get_by_role("region",name="Tugas perbaikan",exact=True)
    register.get_by_label("Cari",exact=True).fill("Pagination simulasi")
    expect(register.get_by_text("230 record sesuai filter",exact=True)).to_be_visible()
    register.get_by_label("Baris per halaman",exact=True).select_option("100")
    register.get_by_role("button",name="Berikutnya",exact=True).click()
    register.get_by_role("button",name="Berikutnya",exact=True).click()
    expect(register.get_by_text("Halaman 3 dari 3",exact=True)).to_be_visible()
    expect(register.locator("tbody tr")).to_have_count(30)
    register.locator("tbody").get_by_role("checkbox").first.check()
    with admin.expect_download() as selected_export:
        register.get_by_role("button",name="Ekspor pilihan",exact=True).click()
    assert selected_export.value.path().stat().st_size>1000
    register.get_by_role("button",name="Reset filter",exact=True).click()
    print("Lebar halaman, koordinat dan kalender operasional lulus.", flush=True)

    job_title="Inspeksi biaya dan bukti "+number
    nav(staff,"Perawatan")
    staff.get_by_role("tab",name="Preventive Maintenance",exact=True).click()
    request_form=staff.locator(".maintenance-request")
    request_form.get_by_role("button",name="Buat pengajuan maintenance",exact=True).click()
    request_form.get_by_role("combobox",name="Aset",exact=True).fill(number+"-gallery")
    staff.get_by_role("option",name=number+"-gallery · Pompa simulasi foto privat",exact=True).click()
    request_form.get_by_label("Judul pekerjaan",exact=True).fill(job_title)
    request_form.get_by_label("Deskripsi pekerjaan",exact=True).fill("SIMULASI inspeksi filter dan pengujian aliran")
    request_form.get_by_label("Tanggal mulai",exact=True).fill("2031-01-01")
    request_form.get_by_label("Target selesai",exact=True).fill("2031-01-03")
    request_form.get_by_label("Interval hari (0 untuk satu kali)",exact=True).fill("30")
    request_form.get_by_label("Checklist, satu pemeriksaan per baris",exact=True).fill("Periksa filter")
    request_form.get_by_label("Jenis pemeliharaan",exact=True).fill("Inspeksi pompa")
    request_form.get_by_label("Estimasi durasi (menit)",exact=True).fill("90")
    request_form.get_by_label("Rencana tindakan",exact=True).fill("Bersihkan media filter dan uji tekanan")
    request_form.get_by_label("Kebutuhan material dan suku cadang",exact=True).fill("Filter dan seal")
    staff.screenshot(path=out/"maintenance-request-scope.png",animations="disabled")
    with staff.expect_response(lambda response: response.request.method=="POST" and response.url.endswith("/maintenance/requests")) as request_saved:
        request_form.get_by_role("button",name="Kirim untuk persetujuan",exact=True).click()
    requested=request_saved.value
    assert requested.status==201,requested.text()
    work_id=requested.json()["id"]
    def recurring_plan():
        result=api.get("registers/plans",params={"q":job_title})
        assert result.ok,result.text()
        plans=result.json()["items"]
        assert len(plans)==1,plans
        return plans[0]
    assert recurring_plan()["active"] is False
    technician=field.get("auth/me").json()["ID"]
    decision=api.post("maintenance/work-orders/"+work_id+"/approval",data={"action":"approve","assignee_id":technician,"note":"SIMULASI persetujuan independen"})
    assert decision.ok,decision.text()
    assert recurring_plan()["active"] is True
    work_table=staff.get_by_role("region",name="Tugas perbaikan",exact=True)
    work_table.get_by_role("button",name="Muat ulang",exact=True).click()
    work_table.get_by_label("Cari",exact=True).fill(job_title)
    expect(work_table.locator("tbody tr")).to_have_count(1)
    work_table.get_by_role("button",name="Mulai",exact=True).click()
    staff.get_by_role("dialog",name="Ubah status pekerjaan").get_by_role("button",name="Ubah status",exact=True).click()
    work_table.get_by_role("button",name="Rincian dan hasil",exact=True).click()
    work_detail=staff.locator(".maintenance-record").filter(has=staff.get_by_role("heading",name="Rincian pekerjaan dan biaya",exact=True))
    work_detail.get_by_text("Lihat titik aset saat ini", exact=True).click()
    expect(work_detail.get_by_role("region", name="Koordinat aset", exact=True).get_by_text("Hierarki lokasi", exact=True)).to_be_visible()
    evidence_panel=work_detail.locator(".maintenance-evidence")
    work_detail.get_by_label("Diagnosis",exact=True).fill("Filter perlu dibersihkan")
    invoice_data=api.get("reports/export/verification/pdf?session="+session).body()
    assert invoice_data.startswith(b"%PDF"),"Simulation evidence must use an actual generated PDF"
    evidence_panel.get_by_label("File PDF / JPEG / PNG",exact=True).set_input_files({"name":"invoice-simulasi.pdf","mimeType":"application/pdf","buffer":invoice_data})
    evidence_panel.get_by_label("Jenis bukti maintenance",exact=True).select_option("invoice")
    with staff.expect_response(lambda response: response.request.method=="POST" and response.url.endswith("/evidence")) as invoice_saved:
        evidence_panel.get_by_role("button",name="Unggah dokumen pekerjaan",exact=True).click()
    assert invoice_saved.value.ok,invoice_saved.value.text()
    invoice_id=invoice_saved.value.json()["id"]
    expect(evidence_panel.get_by_text("invoice-simulasi.pdf",exact=True)).to_be_visible()
    work_detail.get_by_label("Pencatatan biaya",exact=True).select_option("actual")
    work_detail.get_by_label("Bukti biaya",exact=True).select_option(invoice_id)
    work_detail.get_by_label("Uraian",exact=True).fill("SIMULASI material pemeriksaan")
    work_detail.get_by_label("Satuan",exact=True).fill("liter")
    work_detail.get_by_label("Jumlah",exact=True).fill("1.5")
    work_detail.get_by_label("Harga satuan (rupiah)",exact=True).fill("10000")
    with staff.expect_response(lambda response: response.request.method=="POST" and response.url.endswith("/costs")) as cost_saved:
        work_detail.get_by_role("button",name="Simpan biaya",exact=True).click()
    assert cost_saved.value.ok,cost_saved.value.text()
    expect(work_detail.get_by_label("Diagnosis",exact=True)).to_have_value("Filter perlu dibersihkan")
    work_detail.get_by_label("Akar penyebab",exact=True).fill("Debu pada media filter")
    work_detail.get_by_label("Tindakan perbaikan",exact=True).fill("Pembersihan dan pemasangan ulang filter")
    work_detail.get_by_label("Hasil pengujian",exact=True).fill("Aliran stabil setelah pengujian")
    work_detail.get_by_label("Downtime aktual (menit)",exact=True).fill("25")
    work_detail.get_by_label("Temuan inspeksi",exact=True).fill("Filter berdebu; dudukan tetap baik")
    work_detail.get_by_label("Rekomendasi tindak lanjut",exact=True).fill("Periksa filter pada jadwal berikutnya")
    work_detail.get_by_label("Hasil pemeriksaan",exact=True).fill("Tekanan dan aliran kembali normal")
    work_detail.get_by_label("Kondisi setelah perbaikan",exact=True).select_option("baik")
    work_detail.get_by_role("checkbox",name="Periksa filter",exact=True).check()
    with staff.expect_response(lambda response: response.request.method=="PATCH" and response.url.endswith("/"+work_id)) as submitted:
        work_detail.get_by_role("button",name="Kirim hasil dan biaya untuk verifikasi",exact=True).click()
    assert submitted.value.ok,submitted.value.text()
    saved_result=field.get("maintenance/work-orders/"+work_id+"/detail").json()
    assert saved_result["inspection_result"]["condition_after"]=="baik",saved_result
    register.get_by_label("Cari",exact=True).fill(job_title)
    expect(register.locator("tbody tr")).to_have_count(1)
    register.get_by_role("button",name="Selesaikan",exact=True).click()
    with admin.expect_response(lambda response: response.request.method=="PATCH" and response.url.endswith("/"+work_id)) as verified_response:
        admin.get_by_role("dialog",name="Ubah status pekerjaan").get_by_role("button",name="Ubah status",exact=True).click()
    assert verified_response.value.ok,verified_response.value.text()
    expect(admin.get_by_role("dialog",name="Ubah status pekerjaan")).not_to_be_visible()
    expect(register.get_by_text("Selesai",exact=True)).to_be_visible()
    verified=api.get("assets/"+gallery_asset+"/maintenance")
    assert verified.ok and verified.json()["all_time"]=="15000.00",verified.text()
    admin.screenshot(path=out/"maintenance-verified-with-evidence.png")
    print("Pengajuan, persetujuan, pelaksanaan, invoice privat, biaya dan verifikasi maintenance lulus.",flush=True)
    nav(admin,"Pusat laporan")
    report_center=admin.get_by_role("region",name="Pusat laporan",exact=True)
    expect(report_center.get_by_label("Jenis laporan",exact=True).locator("option")).to_have_count(12)
    report_center.get_by_label("Jenis laporan",exact=True).select_option("maintenance-cost")
    report_table=report_center.get_by_role("region",name="Biaya maintenance",exact=True)
    report_table.get_by_label("Cari",exact=True).fill(job_title)
    expect(report_table.locator("tbody tr")).to_have_count(1)
    with admin.expect_download() as cost_report:
        report_table.get_by_role("button",name="Ekspor hasil filter",exact=True).click()
    assert cost_report.value.suggested_filename.endswith(".xlsx")
    with admin.expect_download() as cost_pdf:
        report_table.get_by_role("button",name="Ekspor PDF",exact=True).click()
    assert cost_pdf.value.path().read_bytes().startswith(b"%PDF")
    for width in (1366,768,390):
        admin.set_viewport_size({"width":width,"height":844 if width==390 else 768})
        assert admin.evaluate("document.documentElement.scrollWidth<=innerWidth"),("report center",width)
        admin.screenshot(path=out/("reporting-center-"+str(width)+".png"),animations="disabled")
    print("Pusat laporan, filter biaya dan ekspor XLSX/PDF lulus.",flush=True)
    annual_number = number + "-annual"
    create("assets", {**asset, "inventory_no": annual_number, "name": "SIMULASI penyusutan tahunan",
                      "acquired_on": "2026-01-15", "purchase_cost": "1200000", "life_months": 12})
    report_center.get_by_label("Jenis laporan", exact=True).select_option("depreciation-annual")
    report_center.get_by_label("Hitung dari Januari sampai").fill("2026-02")
    annual_report = report_center.get_by_role("region", name="Penyusutan tahun berjalan", exact=True)
    annual_report.get_by_label("Cari", exact=True).fill(annual_number)
    annual_row = annual_report.locator("tbody tr").filter(has_text=annual_number)
    expect(annual_row).to_contain_text("2026-01 / 2026-02")
    expect(annual_row).to_contain_text("Rp200.000")
    expect(annual_row).to_contain_text("Rp1.000.000")
    with admin.expect_download() as annual_export:
        annual_report.get_by_role("button", name="Ekspor hasil filter", exact=True).click()
    assert annual_export.value.path().read_bytes().startswith(b"PK")
    assert admin.evaluate("document.documentElement.scrollWidth<=innerWidth"), "annual report mobile"
    admin.screenshot(path=out / "depreciation-annual-mobile.png", animations="disabled")
    print("Penyusutan tahunan, nilai buku bulan penutup, dan ekspor sesuai filter lulus.", flush=True)
    admin.set_viewport_size({"width": 1366, "height": 768})
    nav(admin, "Penyusutan")
    monthly = admin.locator(".depreciation-report")
    monthly_table = monthly.get_by_role("region", name="Tabel penyusutan bulanan")
    expect(monthly_table.locator("tbody tr")).to_have_count(30)
    first_inventory = monthly_table.locator("tbody th .tabular").first.inner_text()
    totals = monthly.locator(".accounting-totals strong").all_text_contents()
    with admin.expect_response(lambda response: "/asset-accounting/movement?" in response.url and "page=2" in response.url) as second_page:
        monthly.get_by_role("button", name="Berikutnya", exact=True).click()
    assert second_page.value.ok, second_page.value.text()
    expect(monthly_table.locator("tbody th .tabular").first).not_to_have_text(first_inventory)
    expect(monthly.locator(".accounting-totals strong")).to_have_text(totals)
    browser.close()
