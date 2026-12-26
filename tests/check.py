"""Run from the project root with Playwright and Chromium."""
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from threading import Thread
import json
from pathlib import Path
import shutil
from playwright.sync_api import sync_playwright, expect

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=shutil.which("chromium"))
    tab = browser.new_context(viewport={"width": 1360, "height": 820}).new_page()
    tab.set_default_timeout(3000)
    errors = []
    tab.on("pageerror", lambda e: errors.append(str(e)))
    server = ThreadingHTTPServer(("127.0.0.1",0),SimpleHTTPRequestHandler)
    Thread(target=server.serve_forever,daemon=True).start()
    tab.goto(f"http://127.0.0.1:{server.server_port}/index.html")
    def click(selector):
        tab.locator(selector).click()
    def upload(data):
        tab.locator("#file").set_input_files(dict(name="test.json", mimeType="application/json", buffer=json.dumps(data).encode()))
    tab.on("dialog", lambda d: d.accept())
    assert tab.locator(".cell").count() == 6
    assert json.loads(tab.locator("#sample").text_content()) == json.loads(Path("examples/nexus.json").read_text(encoding="utf-8"))
    node = tab.locator('[data-id="D-02"]')
    box = node.bounding_box()
    x, y = box["x"]+40, box["y"]+35
    tab.mouse.move(x,y)
    tab.mouse.down()
    tab.mouse.move(x+30,y+40,steps=8)
    tab.mouse.up()
    assert node.bounding_box()["x"] > box["x"] + 20
    tab.fill("#rules","约束 <img src=x onerror=alert(1)>")
    click("#add")
    tab.fill("#name","新模块")
    click("#connect")
    click('[data-id="D-01"]')
    assert tab.locator(".cell").count() == 7
    with tab.expect_download() as download:
        click("#save")
    data = json.loads(download.value.path().read_text())
    assert len(data["links"]) == 7
    assert data["cells"][-1]["title"] == "新模块"
    assert data["cells"][1]["rules"].startswith("约束")
    tab.reload()
    assert tab.locator(".cell").count() == 7
    click("#empty")
    assert tab.locator(".cell").count() == 0
    upload(data)
    assert tab.locator(".cell").count() == 7
    data["links"][0]["to"]="missing"
    upload(data)
    assert tab.locator(".cell").count() == 7
    expect(tab.locator("#msg")).to_contain_text("无效")
    click("#demo")
    click("#check")
    assert "通过" in tab.inner_text("#msg")
    click('[data-id="D-01"]')
    click("#connect")
    click('[data-id="D-02"]')
    click("#check")
    assert "环路" in tab.inner_text("#msg")
    click("#remove")
    assert tab.locator(".cell").count() == 5
    click("#demo")
    tab.set_viewport_size({"width":390,"height":844})
    click("#fit")
    assert tab.locator(".cell").count() == 6
    def download_json(button):
        with tab.expect_download() as d:
            click(button)
        return json.loads(d.value.path().read_text())

    click("#demo")
    handoff = download_json("#handoff")
    assert handoff == json.loads(Path("examples/D-02-context.json").read_text(encoding="utf-8"))
    upload(handoff)
    expect(tab.locator("#msg")).to_contain_text("无效")
    original = download_json("#save")
    assert tab.is_disabled("#undo")
    click("#remove")
    assert tab.locator(".cell").count() == 5
    click("#undo")
    assert download_json("#save") == original
    click("#redo")
    assert tab.locator(".cell").count() == 5
    click("#undo")
    tab.select_option("#jump", "D-02")
    tab.select_option("#parentCell", "D-01")
    assert tab.is_disabled("#redo")
    tab.select_option("#jump", "D-01")
    assert not tab.locator('#parentCell option[value="D-02"]').count()
    tab.select_option("#jump", "D-02")
    tab.select_option("#jump", "G-01")
    tab.select_option("#parentCell", "D-02")
    tab.select_option("#jump", "D-01")
    before_fold = download_json("#save")
    click("#fold")
    assert tab.locator(".cell").count() == 4
    assert download_json("#save") == before_fold
    tab.select_option("#jump","G-01")
    assert tab.locator(".cell").count() == 6
    assert download_json("#handoff")["ancestors"] == ["D-02", "D-01"]
    tab.select_option("#jump", "D-02")
    tab.fill("#width", "320")
    tab.press("#width", "Tab")
    tab.fill("#requirement", "拒绝类型漂移")
    click("#addCheck")
    tab.select_option("#status","已验收")
    click("#check")
    assert "未通过" in tab.inner_text("#msg")
    tab.locator("#criteria input[type=checkbox]").check()
    tab.fill("#criteria input[type=text]", "71752d3 · test")
    click("#check")
    assert "通过" in tab.inner_text("#msg")
    edited = download_json("#save")
    upload(edited)
    assert download_json("#save") == edited
    context = download_json("#handoff")
    assert context["focus"]["id"] == "D-02"
    assert context["focus"]["width"] == 320
    assert context["focus"]["criteria"][0]["evidence"] == "71752d3 · test"
    assert context["ancestors"] == ["D-01"]
    assert context["affected"] == ["D-03"]
    assert "G-01" in context["dependencies"]
    assert "C-02" not in {c["id"] for c in context["neighbors"]}
    edited["cells"][1]["criteria"][0]["done"] = "true"
    upload(edited)
    expect(tab.locator("#msg")).to_contain_text("无效")
    assert download_json("#save")["cells"][1]["criteria"][0]["done"] is True
    click("#demo")
    # A stale tab must not replace a more recent draft on edit or reload.
    key = "wex-grid.draft.v1"
    other = tab.context.new_page()
    other.goto(tab.url)
    tab.fill("#project", "最新蓝图")
    other.fill("#project", "较早的窗口")
    read = lambda: tab.evaluate("k=>localStorage.getItem(k)", key)
    assert json.loads(read())["title"] == "最新蓝图"
    assert "其他" in other.inner_text("#warning")
    other.close()
    tab.evaluate("k=>localStorage.setItem(k,'broken')", key)
    tab.reload()
    assert read() == "broken"
    assert "损坏" in tab.inner_text("#warning")
    click("#recover")
    assert json.loads(read())["format"] == "wex-grid/1"
    tab.add_init_script("Storage.prototype.setItem=()=>{throw new Error('quota')}")
    tab.reload()
    tab.fill("#project", "未保存")
    assert "导出" in tab.inner_text("#warning")
    assert json.loads(read())["title"] != "未保存"
    with tab.expect_download() as download:
        click("#save")
    assert json.loads(download.value.path().read_text())["title"] == "未保存"
    phone = browser.new_page(viewport={"width":390,"height":844},has_touch=True,is_mobile=True)
    phone.goto(tab.url)
    phone.select_option("#jump", "G-01")
    assert phone.inner_text("#code") == "G-01"
    focus = phone.locator('[data-id="G-01"]').bounding_box()
    assert focus["width"] >= 210 and focus["x"] >= 0 and focus["x"]+focus["width"] <= 390
    phone.tap("#connect")
    phone.select_option("#jump","D-01")
    assert "7 条关系" in phone.inner_text("#info")
    phone.close()
    assert not errors, errors
    browser.close()
