"""Exercise the full Nexus blueprint in the actual offline editor."""
import json
import shutil
import argparse
from pathlib import Path
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright, expect

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument("--refresh",action="store_true",help="Update the three project views from a verified export")
args=parser.parse_args()
root = Path("projects/nexus")
data = json.loads((root / "blueprint.json").read_text(encoding="utf-8"))
server = ThreadingHTTPServer(("127.0.0.1",0), SimpleHTTPRequestHandler)
Thread(target=server.serve_forever,daemon=True).start()
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=shutil.which("chromium"))
    page = browser.new_page(viewport={"width":1850,"height":1140})
    page.set_default_timeout(3000)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    replies=[]
    page.on("dialog", lambda d: d.accept(replies.pop(0)) if replies else d.accept())
    page.goto(f"http://127.0.0.1:{server.server_port}/index.html")
    page.set_input_files("#file",root/"blueprint.json")
    expect(page.locator(".cell")).to_have_count(36)
    page.click("#check")
    expect(page.locator("#msg")).to_contain_text("检查通过")
    page.select_option("#jump","D-04")
    page.click("#fit")
    def export(selector):
        with page.expect_download() as result:
            page.click(selector)
        raw=result.value.path().read_text(encoding="utf-8")
        return raw if selector=="#mobile" else json.loads(raw)
    expect(page.locator("#edges line")).to_have_count(7)
    page.click("#lineMode")
    expect(page.locator("#edges line")).to_have_count(82)
    page.click("#lineMode")
    assert export("#save")==data
    context=export("#handoff")
    assert context["focus"]["id"]=="D-04"
    assert context["source"]==data["source"]
    assert {r["id"] for r in context["focus"]["criteria"] if not r["done"]}=={"AC-6"}
    assert context["ancestors"]==["D"] and context["affected"]==["D-05"]
    assert set(context["dependencies"])=={
        "D-02","D-01","E-01","G-01","B-02","B-03","B-04","E-05","C-05","E-04",
        "B-05","C-04","G-02","C-03","B-01","C-01","E-03","A-03","E-02"}
    assert not errors,errors

    packet=export("#layered")
    assert packet["globalRules"]==data["globalRules"]
    assert packet["focus"]["detail"]["failure"] and packet["focus"]["level"]==4
    neighbors={c["id"]:c for c in packet["neighbors"]}
    assert neighbors["D-02"]["level"]==2 and neighbors["D-02"]["inputs"]
    assert neighbors["G-01"]["level"]==1 and "rules" not in neighbors["G-01"]
    assert neighbors["B-05"]["level"]==1 and "A-02" not in neighbors
    assert all("detail" not in c for c in neighbors.values())
    assert {key for key,c in neighbors.items() if c["level"]==2}=={"D","B-02","B-03","D-02","D-05","C-05","E-05"}
    assert packet["source"]==data["source"]
    mobile=export("#mobile")
    assert mobile.count("\n## ")==37 and data["source"]["commit"] in mobile
    assert "D-04 旧组合兼容迁移" in mobile and "- [ ] 服务端交付" in mobile
    for source in ("C-05","E-05"):
        page.select_option("#jump",source)
        page.fill("#rules","模拟验收依赖变化")
        assert source in next(c for c in export("#save")["cells"] if c["id"]=="D-04")["review"]
        page.click("#undo")
    page.select_option("#jump","G-01")
    page.fill("#rules","临时变化，仅验证复核传播")
    cells={c["id"]:c for c in export("#save")["cells"]}
    assert cells["D-04"]["review"]==["G-01"] and not cells["B-05"].get("review")
    page.select_option("#jump","D-04")
    page.get_by_text("分层文本与模板",exact=True).click()
    replies.extend(["迁移","如何对照旧行为？"])
    page.click("#newTemplate")
    expect(page.locator("#template")).to_have_value("迁移")
    assert export("#save")["templates"]==[{"name":"迁移","prompt":"如何对照旧行为？"}]
    page.click("#layerFields details:nth-child(3) summary")
    note="<img src=x onerror=alert(1)>"
    page.fill("#detail-design",note)
    page.select_option("#template","自由文本")
    assert export("#layered")["focus"]["detail"]["design"]==note
    assert not page.locator("#layerFields img").count()
    note_view=export("#mobile")
    assert note not in note_view and "&lt;img" in note_view
    assert not errors, errors
    saved=export("#save")
    def upload(obj):
        page.set_input_files("#file",{"name":"copy.json","mimeType":"application/json",
                                      "buffer":json.dumps(obj).encode()})
    upload(saved)
    expect(page.locator("#code")).to_have_text("A-01")
    assert export("#save")==saved
    upload(dict(saved, templates=saved["templates"] * 2))
    expect(page.locator("#msg")).to_contain_text("原草稿已保留")
    assert export("#save")==saved
    browser.close()
server.shutdown()

# The checked-in phone view and both packets must describe the same revision.
views = {"D-04-context.json": context, "D-04-layers.json": packet, "cells.md": mobile}
for name, view in views.items():
    path=root / name
    rendered=view if isinstance(view,str) else json.dumps(view,ensure_ascii=False,indent=2)+"\n"
    if args.refresh:
        path.write_text(rendered,encoding="utf-8")
    assert path.read_text(encoding="utf-8")==rendered, f"{name} is stale. Review the blueprint and run python tests/nexus.py --refresh"
