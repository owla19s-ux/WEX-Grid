"""Run from repo root on Linux with Go, Chromium and Playwright installed."""
import json
import os
import pathlib
import subprocess
import tempfile
import time
import urllib.request
from playwright.sync_api import sync_playwright

url = 'http://127.0.0.1:8765'
with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw:
    root = pathlib.Path(tmp)
    app = root / 'app'
    data = app / 'Projects'
    data.mkdir(parents=True)
    demo = json.loads(pathlib.Path('examples/project.json').read_text())
    (data / 'demo.json').write_text(json.dumps(demo))
    demo.update(name='Other', externalID=9007199254740993, security='important')
    demo['cells'][1].pop('dependencies')
    (data / 'other.json').write_text(json.dumps(demo))
    subprocess.run(['go','build','-o',app/'check','.'],check=True)
    server = subprocess.Popen([app/'check'], cwd=app, env=dict(os.environ,HOME=tmp))
    try:
        for _ in range(100):
            if server.poll() is not None:
                raise RuntimeError('Stop existing server before test')
            try:
                urllib.request.urlopen(url).close()
                break
            except OSError:
                time.sleep(.03)
        browser = pw.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox'])
        t = browser.new_page()
        t.set_default_timeout(5000)
        t.on('dialog',lambda d:d.accept('New project') if d.type=='prompt' else d.accept())
        t.goto(url)
        t.wait_for_selector('.card')
        # Pause one poll while the user switches projects.
        t.evaluate("""()=>{const orig=window.fetch;window.fetch=async(...args)=>{
            if(args[0]==='/api/project_revision'){
              window.fetch=orig;await new Promise(r=>window.release=r)
            }return orig(...args)
        };load(key)}""")
        t.select_option('#projects','other')
        t.evaluate('release()')
        t.wait_for_function("key==='other'&&!busy")
        t.click('.card[data-id="AB002"]')
        assert '依赖文件' in t.inner_text('#readyStatus')
        t.fill('#requirements','changed')
        t.click('#save')
        t.wait_for_function('!dirty')
        projects = root/'WEX-Grid-Data'/'Projects'
        stored = json.loads((projects/'other.json').read_text())
        assert stored['externalID']==9007199254740993
        assert 'dependencies' not in stored['cells'][1]
        assert stored['cells'][1]['requirements']=='changed'
        assert 'changed' not in (projects/'demo.json').read_text()
        assert t.evaluate("task('AB002').project.security")=='important'
        t.get_by_text('依赖待确认',exact=False).click()
        t.fill('#acceptance','checked')
        assert t.evaluate("task('AB002').readiness.ready")
        t.click('#sceneOpen')
        t.select_option('#scopeType','task')
        t.click('#sceneDownload')
        t.wait_for_timeout(400)
        exported=list((root/'WEX-Grid-Data'/'Exports').rglob('*.json'))
        assert len(exported)==1 and json.loads(exported[0].read_text())['readiness']['ready']
        t.click('#sceneBox button:text("关闭")')
        t.click('#new')
        t.click('#save')
        t.wait_for_function("!dirty&&key&&key===document.querySelector('#projects').value")
        assert t.inner_text('#projects option:checked')=='New project'
        t.click('#folderButton')
        t.wait_for_function("document.getElementById('projectDir').value.length>0")
        assert pathlib.Path(t.input_value('#projectDir'))==projects
        browser.close()
    finally:
        server.terminate()
        server.wait()
