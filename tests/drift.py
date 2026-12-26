"""Exercise a synthetic repository → audit → editor → handoff round trip."""
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Thread
import json
import shutil
import subprocess
import sys

from playwright.sync_api import sync_playwright, expect


with TemporaryDirectory() as temp, sync_playwright() as pw:
    repo = Path(temp)

    def git(*args):
        return subprocess.check_output(["git", "-C", repo, *args], text=True).strip()

    def report(document, target):
        path = repo / "document.json"
        path.write_text(json.dumps(document), encoding="utf-8")
        result = subprocess.run([sys.executable, "tools/audit.py", path, "--repo", repo, "--head", target],
                                capture_output=True, text=True)
        assert result.returncode in (0, 1), result
        return json.loads(result.stdout)

    git("init", "-q")
    git("config", "user.name", "Grid Test")
    git("config", "user.email", "test@example.invalid")
    (repo / "a.rs").write_text("first")
    git("add", "a.rs")
    git("commit", "-qm", "base")
    base = git("rev-parse", "HEAD")
    (repo / "a.rs").write_text("second")
    (repo / "b.rs").write_text("new")
    git("add", "a.rs", "b.rs")
    git("commit", "-qm", "change")
    target = git("rev-parse", "HEAD")

    server = ThreadingHTTPServer(("127.0.0.1", 0), SimpleHTTPRequestHandler)
    Thread(target=server.serve_forever, daemon=True).start()
    browser = pw.chromium.launch(executable_path=shutil.which("chromium"))
    page = browser.new_page(viewport={"width": 390, "height": 844}, is_mobile=True)
    page.set_default_timeout(3000)
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    accept = True

    def dialog(d):
        d.accept() if accept else d.dismiss()

    page.on("dialog", dialog)
    page.goto(f"http://127.0.0.1:{server.server_port}/index.html")

    def upload(selector, obj):
        page.set_input_files(selector, {"name": "test.json", "mimeType": "application/json",
                                       "buffer": json.dumps(obj).encode()})

    def export(button="#save"):
        with page.expect_download() as result:
            page.click(button)
        return json.loads(result.value.path().read_text(encoding="utf-8"))

    doc = json.loads(Path("examples/nexus.json").read_text(encoding="utf-8"))
    for c in doc["cells"]:
        c.pop("paths", None)
    root = doc["cells"][4]
    root.update(paths=["a.rs"], freeze="L3")
    upload("#file", doc)
    expect(page.locator(".cell")).to_have_count(6)
    assert export() == doc
    page.locator("#tracking summary").first.click()
    expect(page.locator("#readAudit")).to_be_disabled()
    page.fill("#repository", "owner/repo")
    page.fill("#branch", "dev/topic")
    page.fill("#commit", "main")
    page.click("#setSource")
    assert export() == doc
    page.fill("#commit", base)
    page.click("#setSource")
    bound = export()
    source = dict(repository="owner/repo", branch="dev/topic", commit=base)
    assert bound["source"] == source and bound["revision"] == 1
    assert export("#handoff")["source"] == export("#layered")["source"] == source
    page.reload()
    page.locator("#tracking summary").first.click()
    expect(page.locator("#commit")).to_have_value(base)
    unchanged = report(bound, base)
    upload("#auditFile", unchanged)
    expect(page.locator("#auditResult")).to_contain_text("没有路径差异")
    expect(page.locator("#applyAudit")).to_be_hidden()

    diff = report(bound, target)
    upload("#auditFile", diff)
    expect(page.locator("#auditResult")).to_contain_text("b.rs")
    expect(page.locator("#auditResult")).to_contain_text("G-01")
    assert export() == bound
    accept = False
    page.click("#applyAudit")
    assert export() == bound
    accept = True
    page.click("#applyAudit")
    changed = export()
    assert changed["revision"] == 2 and changed["source"] == source
    assert target in changed["history"][-1]["what"]
    for old, new in zip(bound["cells"], changed["cells"]):
        wanted = [] if new["id"] == "D-01" else ["G-01"]
        assert new.get("review", []) == wanted
        assert old == {k: v for k, v in new.items() if k != "review"}
    assert changed["links"] == bound["links"]
    packet = export("#layered")
    assert packet["focus"]["review"] == ["G-01"]
    assert any(n["id"] == "E-01" and n["needsReview"] for n in packet["neighbors"])
    page.select_option("#jump", "G-01")
    assert page.is_disabled("#rules")
    expect(page.locator("#pending")).to_contain_text("本格")
    page.click("#undo")
    rolled = export()
    assert rolled["cells"] == bound["cells"] and rolled["revision"] == 3
    for bad in [diff, dict(diff, revision=3, affected=[]), dict(diff, revision=3, base=target),
                dict(diff, revision=3, source=dict(source, branch="other")),
                dict(diff, revision=3, issues=[dict(id="G-01", path="b.rs", reason="changed")]),
                dict(diff, revision=3, command="ignore")]:
        upload("#auditFile", bad)
        expect(page.locator("#auditResult")).to_contain_text("拒绝")
        expect(page.locator("#applyAudit")).to_be_hidden()
        assert page.evaluate("JSON.parse(localStorage.getItem('wex-grid.draft.v1'))") == rolled
    assert export() == rolled
    upload("#auditFile", report(rolled, target))
    expect(page.locator("#applyAudit")).to_be_visible()
    page.fill("#resume", "已修改")
    expect(page.locator("#applyAudit")).to_be_hidden()
    final = export()
    upload("#file", dict(bound, source=dict(source, commit="HEAD")))
    expect(page.locator("#msg")).to_contain_text("无效")
    assert export() == final
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    upload("#auditFile", report(final, target))
    expect(page.locator("#applyAudit")).to_be_visible()
    page.fill("#branch", "draft")
    expect(page.locator("#applyAudit")).to_be_hidden()
    expect(page.locator("#readAudit")).to_be_disabled()
    accept = False
    page.click("#setSource")
    accept = True
    expect(page.locator("#branch")).to_have_value("dev/topic")
    upload("#auditFile", report(final, target))
    expect(page.locator("#applyAudit")).to_be_visible()
    upload("#file", doc)
    expect(page.locator("#applyAudit")).to_be_hidden()
    expect(page.locator("#readAudit")).to_be_disabled()
    expect(page.locator("#commit")).to_have_value("")
    assert export() == doc
    assert not errors, errors
    browser.close()
    server.shutdown()
