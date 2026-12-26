"""Run from the project root with Playwright and Chromium."""
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from threading import Thread
import json
from pathlib import Path
import shutil
from playwright.sync_api import sync_playwright

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=shutil.which("chromium"))
    tab = browser.new_page(viewport={"width": 1360, "height": 820})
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
    assert "无效" in tab.inner_text("#msg")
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
    assert not errors, errors
    browser.close()
