"""Run against the workspace Vite dev server using WBL_LOCAL_TEST_URL."""
import os
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.parse import urlparse

from playwright.sync_api import expect, sync_playwright

from browser_engine import launch


def test_register(page, url):
    page.goto(url)
    region = page.get_by_role("region", name="Tabel Register")
    table = region.get_by_role("table", name="Register")
    primary = table.get_by_role("columnheader").nth(1)
    handle = primary.get_by_role("separator", name="Lebar Aset")
    expect(handle).to_have_attribute("aria-valuenow", "250")
    handle.press("ArrowRight")
    expect(handle).to_have_attribute("aria-valuenow", "266")
    handle.press("End")
    handle.press("ArrowRight")
    expect(handle).to_have_attribute("aria-valuenow", handle.get_attribute("aria-valuemax"))
    handle.press("Home")
    handle.press("ArrowLeft")
    expect(handle).to_have_attribute("aria-valuenow", handle.get_attribute("aria-valuemin"))
    handle.hover()
    box = handle.evaluate("el => el.getBoundingClientRect().toJSON()")
    x, y = box["x"] + box["width"] / 2, box["y"] + box["height"] / 2
    page.mouse.move(x, y)
    page.mouse.down()
    page.mouse.move(x + 80, y)
    page.mouse.up()
    expect(handle).to_have_attribute("aria-valuenow", "190")
    page.reload()
    expect(handle).to_have_attribute("aria-valuenow", "190")
    expect(primary).to_have_attribute("data-pinned", "primary")
    first = table.get_by_role("row").nth(1).get_by_role("cell")
    original_x = [first.nth(i).bounding_box()["x"] for i in range(3)]
    original_y = primary.bounding_box()["y"]
    region.evaluate("el => el.scrollTo(140, 100)")
    assert region.evaluate("el => el.scrollTop > 0 && el.scrollLeft > 0")
    assert primary.bounding_box()["y"] == original_y
    assert [first.nth(i).bounding_box()["x"] for i in range(2)] == original_x[:2]
    assert first.nth(2).bounding_box()["x"] < original_x[2]

    page.set_viewport_size({"width": 320, "height": 690})
    expect(primary).not_to_have_attribute("data-pinned", "primary")
    region.evaluate("el => el.scrollTo(el.scrollWidth, 0)")
    page.wait_for_function("""() => document.querySelector("th:last-child").getBoundingClientRect().left < innerWidth""")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.get_by_text("Kolom", exact=True).click()
    option = page.get_by_role("checkbox", name="Tampilkan Status")
    expect(option).to_be_in_viewport()
    option.click()
    expect(table.get_by_role("button", name="Status")).to_have_count(0)


if __name__ == "__main__":
    base = os.environ.get("WBL_LOCAL_TEST_URL", "http://localhost:5173")
    if urlparse(base).hostname not in ("localhost", "127.0.0.1"):
        raise ValueError("Use the local workspace Vite server.")
    workspace = Path(__file__).resolve().parents[1] / "apps" / "workspace"
    with TemporaryDirectory(dir=workspace) as folder, sync_playwright() as pw:
        fixture = Path(folder) / "index.html"
        fixture.write_text("""<!doctype html><html lang="id"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Register</title>
<div id="root"></div><script type="module">
import React from 'react';
import {createRoot} from 'react-dom/client';
import '@wbl/design-tokens/style.css';
import '/src/style.css';
import {EnterpriseDataTable} from '/src/components/EnterpriseDataTable.tsx';
const columns = ['Aset','Status','Kategori','Unit','Lokasi','Jumlah'].map(name =>
  ({name, render: record => name + ' ' + record.id}));
const items = Array.from({length:25}, (_, i) => ({id:String(i)}));
const remote = {path:'/register', api:async () => ({items,total:25,facets:{}})};
createRoot(document.querySelector('#root')).render(
  React.createElement(EnterpriseDataTable, {title:'Register', columns, remote}));
</script></html>""", encoding="utf-8")
        browser = launch(pw)
        page = browser.new_page(viewport={"width": 800, "height": 650})
        test_register(page, f"{base.rstrip('/')}/{fixture.parent.name}/index.html")
        browser.close()
