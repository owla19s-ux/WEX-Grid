"""Linux integration check. Chromium substitutes for the WebView2 message transport."""
import os, pathlib, socket, subprocess, tempfile, urllib.request, json
from playwright.sync_api import sync_playwright

with tempfile.TemporaryDirectory() as temp, socket.socket() as busy, sync_playwright() as pw:
    app = pathlib.Path(temp)/'app'
    app.mkdir()
    busy.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
    busy.bind(('127.0.0.1',8765))
    busy.listen()
    subprocess.run(['go','build','-o',app/'core','.'],check=True)
    proc = subprocess.Popen([app/'core','--desktop'],cwd=app,env=dict(os.environ,HOME=temp),
                            stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
    def exchange(msg):
        print(msg,file=proc.stdin,flush=True)
        return proc.stdout.readline()
    try:
        browser = pw.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox'])
        t=browser.new_page()
        t.on('pageerror',lambda e:print('error',e))
        t.on('dialog',lambda d:(print(d.message),d.accept()))
        t.expose_function('exchange',exchange)
        t.add_init_script("""window.chrome.webview={
          addEventListener:(k,cb)=>window.receive=cb,
          postMessage:msg=>msg==="grid:connected" ? window.ack=true : exchange(msg).then(data=>receive({data}))
        }""")
        url='https://wex-grid.invalid/index.html'
        html=pathlib.Path('index.html').read_text().replace('<html lang="zh-CN">','<html lang="zh-CN" data-desktop>')
        t.route(url,lambda route:route.fulfill(content_type="text/html; charset=utf-8",body=html))
        t.goto(url)
        t.wait_for_function("window.ack && document.documentElement.dataset.boot==='ok'",timeout=5000)
        t.set_default_timeout(4000)
        t.click('#homeInbox')
        t.fill('#ideaText','一句话')
        t.click('#ideaSave')
        t.wait_for_selector('#ideaList article')
        t.click('#ideaList button:text("编辑")')
        t.select_option('#ideaDest','demo')
        t.click('#ideaSave')
        t.wait_for_function("document.querySelector('#ideaCancel').hidden")
        t.evaluate("inboxBox.close()")
        t.evaluate("openProject('demo')")
        t.click('#layerInbox')
        assert t.locator('#ideaList article').count()==1
        t.click('#ideaList button:text("转正式")')
        t.wait_for_selector('#ideaCode')
        code=t.input_value('#ideaCode')
        t.click('#targetSave')
        t.wait_for_function("!inboxBox.open")
        t.wait_for_function("code=>find(code)?.requirements==='一句话'",arg=code,timeout=6000)
        assert t.evaluate("code=>find(code)?.requirements",code)=='一句话'
        t.click('#layerInbox')
        assert t.locator('#ideaList article').count()==0
        t.evaluate("inboxBox.close()")
        t.click('#tabHome')
        t.click('#homeInbox')
        t.click('#ideaArchives')
        t.wait_for_selector('#ideaVersion')
        t.select_option('#ideaVersion',index=1)
        t.wait_for_function("document.querySelector('#archivePreview').textContent.includes('一句话')")
        t.click('#ideaRestore')
        t.wait_for_selector('#ideaList article')
        t.click('#ideaExport')
        t.wait_for_function("!document.querySelector('#ideaArchiveBox').open")
        for i in range(60):
            files=list((pathlib.Path(temp)/'WEX-Grid-Data'/'Exports').rglob('L00-all.json'))
            if files: break
            t.wait_for_timeout(50)
        rows=json.loads(files[0].read_text())
        assert len(rows)==1 and rows[0]['text']=='一句话' and 'revision' not in rows[0]
        print('inbox pass')
        browser.close()
    finally:
        proc.stdin.close()
        assert proc.wait(timeout=8)==0
