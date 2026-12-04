"""Run explicit, mutating smoke checks against an isolated Vercel demo preview."""
import json
import os
from datetime import datetime, timedelta, timezone
from decimal import Decimal
from pathlib import Path
from urllib.parse import urlparse
from uuid import uuid4

from playwright.sync_api import sync_playwright, expect
from browser_engine import launch

base = os.environ["WBL_PREVIEW_TEST_URL"].rstrip("/")
target = urlparse(base)
if (os.environ.get("WBL_PREVIEW_TEST_CONFIRM") != "isolated-demo"
        or target.scheme != "https" or not target.hostname.endswith(".vercel.app")
        or target.hostname == "asset-wbl.vercel.app"):
    raise ValueError("Requires an explicitly confirmed isolated HTTPS preview")
oidc = os.environ.get("VERCEL_OIDC_TOKEN", "")
engine = os.environ.get("WBL_TEST_BROWSER", "chromium")
output = Path(__file__).parent / "screenshots" / "preview" / engine
output.mkdir(parents=True, exist_ok=True)
number = "PREVIEW-" + uuid4().hex[:10]
results = {"url": base, "browser": engine, "roles": {}, "checks": []}

with sync_playwright() as pw:
    browser = launch(pw)
    api = {}
    pages = {}
    for role in ("admin", "staff", "reporter"):
        context = browser.new_context(viewport={"width": 390 if role == "reporter" else 1366, "height": 844 if role == "reporter" else 768})
        def route_request(route):
            headers = dict(route.request.headers)
            if oidc and urlparse(route.request.url).hostname == target.hostname:
                headers["x-vercel-trusted-oidc-idp-token"] = oidc
            route.continue_(headers=headers)
        context.route("**/*", route_request)
        page = context.new_page()
        page.goto(base + ("/pelaporan/" if role == "reporter" else "/"))
        page.get_by_label("Email", exact=True).fill(role + "@demo.wbl.test")
        page.get_by_label("Kata sandi", exact=True).fill("DemoReport!2026" if role == "reporter" else "Demo" + role.title() + "!2026")
        page.get_by_role("button", name="Masuk ke portal" if role == "reporter" else "Masuk", exact=True).click()
        expect(page.get_by_role("heading", name="Laporan baru" if role == "reporter" else "Ringkasan aset", exact=True)).to_be_visible()
        token = page.evaluate("sessionStorage.getItem('wbl_report_token')" if role == "reporter" else "sessionStorage.getItem('wbl_token')")
        headers = {"Authorization": "Bearer " + token}
        if oidc:
            headers["x-vercel-trusted-oidc-idp-token"] = oidc
        api[role] = pw.request.new_context(base_url=base + "/api/v1/", extra_http_headers=headers)
        me = api[role].get("auth/me")
        assert me.ok and me.json()["Role"] == role, (role, me.status)
        results["roles"][role] = {"username": role + "@demo.wbl.test", "login": "passed"}
        pages[role] = page
        assert page.evaluate("document.documentElement.scrollWidth<=innerWidth"), role
        page.screenshot(path=output / (role + "-login.png"), animations="disabled")
        print(role + " preview login passed", flush=True)

    png = pages["admin"].screenshot(type="png")
    health = api["admin"].get(base + "/health")
    assert health.status == 200 and health.json()["status"] == "ok"
    spec = api["admin"].get("openapi.json")
    assert spec.ok and "/api/v1/assets/{id}/coordinates" in spec.json()["paths"]
    assert api["staff"].get("admin/users").status == 403
    assert api["reporter"].get("assets").status == 403
    assert api["reporter"].get("document-archive").status == 403
    units = api["admin"].get("master/units").json()
    categories = api["admin"].get("master/categories").json()
    category = next(row for row in categories if row["kind"] == "equipment")
    unit = units[0]
    assets = []
    for day, begins, period in (("2026-01-14", "2026-01-01", "2026-01"), ("2026-01-15", "2026-01-01", "2026-01"), ("2026-01-16", "2026-02-01", "2026-02"), ("2026-12-16", "2027-01-01", "2027-01")):
        created = api["admin"].post("assets", data={"inventory_no": number + "-" + day, "name": "SIMULASI preview cutoff " + day, "category_id": category["id"], "unit_id": unit["id"], "purchase_cost": "1200000", "acquired_on": day, "life_months": 12, "residual": "0"})
        assert created.status == 201, (created.status, created.text())
        asset = created.json()["id"]
        assets.append(asset)
        summary = api["admin"].get("assets/" + asset + "/financial-summary", params={"period": period})
        assert summary.ok, (summary.status, summary.text())
        assert summary.json()["begins_on"] == begins, summary.json()
        assert summary.json()["monthly_expense"] in ("100000", "100000.00"), summary.json()
    results["checks"].append("cutoff 14/15/16 and year boundary")
    asset = assets[0]
    point_path = "assets/" + asset + "/coordinates"
    point = api["admin"].get(point_path)
    assert point.ok and point.json()["revision"] == 0, point.text()
    position = {"expected_revision": 0, "latitude": -1.2345, "longitude": 116.8001, "source": "manual",
                "observed_at": datetime.now(timezone.utc).isoformat(), "reason": "SIMULASI titik aset preview"}
    assert api["staff"].patch(point_path, data=position).status == 403
    saved_point = api["admin"].patch(point_path, data=position)
    assert saved_point.ok, saved_point.text()
    assert api["admin"].patch(point_path, data=position).status == 409
    assert api["admin"].get(point_path).json()["actual"]["longitude"] == 116.8001
    reset_point = api["admin"].patch(point_path, data={"expected_revision": 1, "latitude": None,
                                                      "longitude": None, "reason": "SIMULASI lepas titik aset"})
    assert reset_point.ok and api["admin"].get(point_path).json()["actual"] is None, reset_point.text()
    results["checks"].append("OpenAPI, coordinate write authorization, conflict and reset")
    current_period = datetime.now(timezone(timedelta(hours=8))).strftime("%Y-%m")
    correction = api["admin"].get("assets/" + asset + "/financial-corrections").json()
    correction_input = {"expected_revision": correction["revision"], "purchase_cost": "1320000.00", "acquired_on": "2026-01-14", "life_months": 12, "residual": "0", "effective_period": current_period, "reason": "SIMULASI koreksi melalui preview terpisah " + number}
    assert api["staff"].post("assets/" + asset + "/financial-corrections", data=correction_input).status == 403
    corrected = api["admin"].post("assets/" + asset + "/financial-corrections", data=correction_input)
    assert corrected.ok, (corrected.status, corrected.text())
    assert api["admin"].post("assets/" + asset + "/financial-corrections", data=correction_input).status == 409
    record = api["admin"].get("assets/" + asset).json()
    summary = api["admin"].get("assets/" + asset + "/financial-summary").json()
    register = api["admin"].get("assets", params={"q": number + "-2026-01-14"}).json()["items"]
    assert len(register) == 1
    assert Decimal(record["purchase_cost"]) == Decimal("1320000")
    assert Decimal(record["book_value"]) == Decimal(summary["book_value"]) == Decimal(register[0]["book_value"])
    filtered = api["admin"].get("dashboard", params={"unit": unit["id"]})
    assert filtered.ok and [row["name"] for row in filtered.json()["units"]] == [unit["name"]]
    assert filtered.json()["total_assets"] == filtered.json()["units"][0]["count"]
    revaluation_asset = assets[1]
    previous = api["admin"].get("assets/" + revaluation_asset + "/financial-summary", params={"period": "2026-02"}).json()["book_value"]
    proposal = api["admin"].post("asset-accounting/revaluations", data={"asset_id": revaluation_asset, "reference_no": "SIMULASI-" + number, "appraisal_on": "2026-02-15", "proposed_value": "900000", "residual": "0", "remaining_months": 10})
    assert proposal.status == 201, (proposal.status, proposal.text())
    approval_path = "asset-accounting/revaluations/" + proposal.json()["id"] + "/approve"
    assert api["staff"].post(approval_path, data={"expected_previous_value": previous}).status == 403
    assert api["admin"].post(approval_path, data={"expected_previous_value": "0"}).status == 409
    approved = api["admin"].post(approval_path, data={"expected_previous_value": previous})
    assert approved.ok, (approved.status, approved.text())
    after = api["admin"].get("assets/" + revaluation_asset + "/financial-summary", params={"period": "2026-03"}).json()
    assert Decimal(after["book_value"]) == Decimal("810000") and Decimal(after["purchase_cost"]) == Decimal("1200000"), after
    results["checks"].append("admin financial correction, staff denial, value consistency, filtered dashboard and revaluation approval")
    photo = api["admin"].post("assets/" + asset + "/photos", multipart={"file": {"name": "simulasi-preview.png", "mimeType": "image/png", "buffer": png}, "caption": "SIMULASI verifikasi penyimpanan preview", "request_key": str(uuid4())})
    assert photo.status == 201, ("private Blob upload", photo.status, photo.text())
    photos = api["admin"].get("assets/" + asset + "/photos").json()
    photo_path = "assets/" + asset + "/photos/" + photos[0]["id"]
    stored = api["admin"].get(photo_path)
    assert stored.ok and stored.body() == png, "private photo changed during storage"
    assert api["reporter"].get(photo_path).status == 403
    anonymous = pw.request.new_context(extra_http_headers={"x-vercel-trusted-oidc-idp-token": oidc} if oidc else {})
    assert anonymous.get(base + "/api/v1/" + photo_path).status == 401
    admin = pages["admin"]
    admin.goto(base + "/assets/" + asset)
    expect(admin.locator(".record-cover")).to_be_visible()
    admin.reload()
    expect(admin.locator(".record-cover")).to_be_visible()
    assert api["admin"].get(photo_path).body() == png
    results["checks"].append("private photo upload/read, refresh and unauthorized denial")
    admin.screenshot(path=output / "asset-photo-after-refresh.png", animations="disabled")
    reporter = pages["reporter"]
    reporter.get_by_label("Cari aset", exact=True).fill(number)
    reporter.get_by_role("button", name=number + "-2026-01-14 · SIMULASI preview cutoff 2026-01-14", exact=True).click()
    reporter.get_by_label("Lokasi kejadian", exact=True).fill("SIMULASI area preview " + number)
    reporter.get_by_label("Uraian kejadian", exact=True).fill("SIMULASI laporan preview dengan bukti privat " + number)
    reporter.get_by_label("Foto pendukung (JPEG/PNG)", exact=True).set_input_files({"name": "simulasi-laporan.png", "mimeType": "image/png", "buffer": png})
    reporter.get_by_role("button", name="Kirim laporan", exact=True).click()
    expect(reporter.get_by_text("Laporan tersimpan. Nomor tiket", exact=False)).to_be_visible()
    reporter.reload()
    history = reporter.locator(".history article").filter(has_text=number)
    expect(history).to_have_count(1)
    history.get_by_role("button", name="Lihat foto", exact=True).click()
    expect(reporter.get_by_alt_text("Foto kerusakan yang dilampirkan", exact=True)).to_be_visible()
    reporter.screenshot(path=output / "reporter-photo-after-refresh.png", animations="disabled")
    reporter.get_by_role("button", name="Tutup foto", exact=True).click()
    results["checks"].append("Vue reporting submission with private photo after refresh")
    reporter_rows = api["reporter"].get("reports").json()
    report_id = next(row["id"] for row in reporter_rows if number in row["description"])
    technician = api["staff"].get("auth/me").json()["ID"]
    before_finance = api["admin"].get("assets/" + assets[2] + "/financial-summary").json()
    today = datetime.now(timezone(timedelta(hours=8))).date().isoformat()
    for kind, maintenance_asset in (("preventive", assets[2]), ("corrective", asset)):
        request = {"kind": kind, "asset_id": maintenance_asset, "title": "SIMULASI " + kind + " " + number, "description": "SIMULASI pemeriksaan dan pengujian preview", "priority": "normal", "starts_on": today, "due_on": today, "interval_days": 30 if kind == "preventive" else 0, "checklist": []}
        if kind == "corrective":
            request["report_id"] = report_id
        requested = api["staff"].post("maintenance/requests", data=request)
        assert requested.status == 201, (requested.status, requested.text())
        work_path = "maintenance/work-orders/" + requested.json()["id"]
        premature = api["staff"].patch(work_path, data={"status": "dikerjakan"})
        assert premature.status == 403, ("unapproved execution", premature.status, premature.text())
        assert api["staff"].post(work_path + "/approval", data={"action": "approve", "assignee_id": technician}).status == 403
        decision = api["admin"].post(work_path + "/approval", data={"action": "approve", "assignee_id": technician, "note": "SIMULASI persetujuan preview"})
        assert decision.ok, (decision.status, decision.text())
        started = api["staff"].patch(work_path, data={"status": "dikerjakan"})
        assert started.ok, (started.status, started.text())
        if kind == "preventive":
            invoice = api["staff"].post(work_path + "/evidence", multipart={"kind": "invoice", "caption": "SIMULASI bukti biaya preview", "request_key": str(uuid4()), "file": {"name": "SIMULASI-bukti-biaya.png", "mimeType": "image/png", "buffer": png}})
            assert invoice.status == 201, (invoice.status, invoice.text())
            cost = api["staff"].post(work_path + "/costs", data={"kind": "material", "stage": "actual", "description": "SIMULASI material " + number, "unit": "unit", "quantity": "1", "unit_price": "15000", "request_key": str(uuid4()), "evidence_id": invoice.json()["id"]})
            assert cost.status == 201, (cost.status, cost.text())
        submitted = api["staff"].patch(work_path, data={"status": "verifikasi", "diagnosis": "SIMULASI pemeriksaan selesai", "action_taken": "SIMULASI pembersihan dan perbaikan", "test_results": "SIMULASI unit berfungsi setelah pengujian", "downtime_minutes": 10})
        assert submitted.ok, (submitted.status, submitted.text())
        assert api["staff"].patch(work_path, data={"status": "selesai"}).status == 403
        verified = api["admin"].patch(work_path, data={"status": "selesai"})
        assert verified.ok, (verified.status, verified.text())
        assert api["admin"].get(work_path + "/detail").json()["status"] == "selesai"
    after_finance = api["admin"].get("assets/" + assets[2] + "/financial-summary").json()
    for key in ("purchase_cost", "book_value", "accumulated_depreciation"):
        assert Decimal(before_finance[key]) == Decimal(after_finance[key]), ("maintenance changed financial basis", key)
    costs = api["admin"].get("assets/" + assets[2] + "/maintenance").json()
    assert Decimal(costs["all_time"]) == Decimal("15000"), costs
    results["checks"].append("preventive and corrective approval through verification; verified costs separate from asset values")
    annual_params = {"period": "2026-02", "id": assets[2]}
    annual = api["admin"].get("registers/depreciation-annual", params=annual_params)
    assert annual.ok, annual.text()
    annual_row = annual.json()["items"][0]
    assert Decimal(annual_row["expense"]) == Decimal("100000")
    assert Decimal(annual_row["book_value"]) == Decimal("1100000")
    assert api["staff"].get("registers/depreciation-annual", params=annual_params).status == 403
    for kind, magic in (("xlsx", b"PK"), ("pdf", b"%PDF")):
        export = api["admin"].get("registers/depreciation-annual", params={**annual_params, "format": kind})
        assert export.ok and export.body().startswith(magic), export.status
    results["checks"].append("annual depreciation totals, close balance, export and staff restriction")
    notices = reporter.get_by_role("region", name="Notifikasi saya", exact=True)
    notices.get_by_role("button", name="Notifikasi", exact=False).click()
    matching = notices.get_by_role("listitem").filter(has_text="SIMULASI corrective " + number)
    notice = matching.first
    expect(notice).to_be_visible()
    notice.get_by_role("button", name="Tandai dibaca", exact=True).click()
    expect(notice.get_by_text("Dibaca", exact=True)).to_be_visible()
    reporter.reload()
    notices.get_by_role("button", name="Notifikasi", exact=False).click()
    expect(notice.get_by_text("Dibaca", exact=True)).to_be_visible()
    results["checks"].append("reporter reads a corrective notice and read state survives refresh")
    browser.close()
output.joinpath("results.json").write_text(json.dumps(results, indent=2))
print("Preview smoke checks passed; broader acceptance criteria remain separate.", flush=True)
