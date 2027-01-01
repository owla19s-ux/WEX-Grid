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
        assert t.locator('#home').is_visible()
        t.wait_for_function("document.querySelector('#health').textContent.includes('端口不可用')",timeout=5000)
        t.click('#homeAI')
        t.click('#aiAuto')
        t.wait_for_function("!document.querySelector('#localTest').disabled")
        t.click('#localTest')
        t.wait_for_function("document.querySelector('#localResult').textContent.includes('自检通过')",timeout=5000)
        t.wait_for_function("document.querySelector('#aiPort').value!=='8765' && document.querySelector('#health').textContent.includes('可用')",timeout=5000)
        assert t.evaluate("""async()=>{
          const first=await api('ai');
          try{await api('ai',{action:'apply',enabled:true,port:8765});return false}
          catch{const last=await api('ai');return last.active&&last.port===first.port}
        }""")
        t.evaluate("document.querySelector('#aiInfo').close()")
        t.click('#wexDemo',timeout=3000)
        assert t.evaluate('p.cells.length')==60
        for mode in ['atlas','stack','iso']:
            t.evaluate("mode=>setMode(mode)",mode)
            if mode!='atlas':
                t.evaluate('rotateView(-55,22)')
            assert t.evaluate("""()=>{
              const titles=[...document.querySelectorAll(".planeTitle rect")];
              const lines=[...document.querySelectorAll("path.routeHit")];
              const right=Math.max(...titles.map(r=>r.getBBox().x+r.getBBox().width));
              return titles.length===5 && lines.length>0 && lines.every(l=>l.getBBox().x>right);
            }"""),mode
        assert t.evaluate("document.querySelectorAll('.atlasSVG .volume').length")>=60
        key=t.evaluate("async()=> (await api('save_project',{data:p})).project")
        assert t.evaluate("async id=>(await api('get_project',{project:id})).blocks.length",key)==15
        with socket.socket() as free:
            free.bind(('127.0.0.1',0))
            port=free.getsockname()[1]
        assert t.evaluate("port=>api('ai',{action:'apply',port,enabled:true})",port)['active']
        def post(path,data):
            return json.load(urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:'+str(port)+path,
                json.dumps(data).encode(),{'Content-Type':'application/json'}),timeout=3))
        assert len(post('/api/get_project',{'project':key})['cells'])==60
        assert 'result' in post('/mcp',{'jsonrpc':'2.0','id':1,'method':'tools/list'})
        # Simulate an AI writing over HTTP while several projects stay open.
        t.click('#save')
        t.wait_for_function("!dirty && !!key && !document.querySelector('main').inert",timeout=5000)
        first=t.evaluate('key')
        t.evaluate("choose('A')")
        for kind in ('structure','content'):
            t.click('#lock-'+kind,timeout=4000)
            t.wait_for_function("kind=>p.blockLocks?.A?.[kind]===true",arg=kind,timeout=4000)
        t.evaluate("choose('A001')")
        assert t.evaluate("!!lockOwner(sel,'structure')&&!!lockOwner(sel,'content')&&!dirty")
        assert t.locator('#name').is_disabled()
        t.evaluate("p.layout.A001.x+=20;change()")
        assert t.evaluate("p.layout.A001.x===lastState.data.layout.A001.x && !dirty")
        t.evaluate("choose('A')")
        for kind in ('structure','content'):
            t.click('#lock-'+kind,timeout=4000)
            t.wait_for_function("kind=>!p.blockLocks?.A?.[kind]",arg=kind,timeout=4000)
        assert t.evaluate("!dirty")
        t.evaluate("rotateView(-36,44);zoom(1.17)")
        pose=t.evaluate("[x,y,z,activeMode,viewAngles.iso]")
        assert not t.evaluate("dirty")
        t.evaluate("id=>openProject(id)",key)
        assert t.locator('.projectTab').count()==2
        t.evaluate("setMode('all');toggleFold('A')")
        assert not t.evaluate("dirty")
        t.evaluate("p.description='unsaved';change()")
        t.click(f'.projectTab[data-key="{first}"]')
        assert t.evaluate('[x,y,z,activeMode,viewAngles.iso]')==pose
        assert t.evaluate('!dirty&&hasDrafts()')
        def update(id,title):
            data=post('/api/get_project',{'project':id,'layout':True})
            data['cells'][0]['name']=title
            post('/api/save_project',{'project':id,'data':data})
        update(first,'External change')
        t.wait_for_function("p.cells[0].name==='External change'",timeout=6000)
        assert t.evaluate('[x,y,z,activeMode,viewAngles.iso]')==pose
        update(key,'conflict')
        t.wait_for_function("opened.some(t=>t.conflict)",timeout=6000)
        t.click(f'.projectTab[data-key="{key}"]')
        assert t.evaluate("dirty&&conflict&&p.description==='unsaved'&&folded('A')")
        t.click('#tabHome')
        new_id=post('/api/save_project',{'data':{'name':'Live new','blocks':[],'cells':[]}})['project']
        t.wait_for_selector(f'#library [data-key="{new_id}"]',timeout=6000)
        assert t.evaluate('key')==key
        t.click(f'.projectTab[data-key="{first}"]')
        assert t.evaluate("!dirty&&hasDrafts()")
        t.click(f'.projectTab[data-key="{key}"]')
        assert t.is_visible("#saveCopy")
        t.evaluate("()=>saveCurrent('local copy')")
        assert t.evaluate("!dirty && p.name==='local copy'")
        assert post('/api/get_project',{'project':key})['cells'][0]['name']=='conflict'
        t.click('.projectTab.chosen .tabClose')
        assert t.evaluate("key") == first
        t.click('#maintOpen',timeout=4000)
        t.wait_for_selector("#maintResult button",timeout=4000)
        t.click('#maintResult button:text("导出检查报告")',timeout=4000)
        t.wait_for_function("!document.querySelector('#maintError').textContent")
        t.click('[data-page=history]',timeout=4000)
        t.locator('#maintResult summary').first.click(timeout=4000)
        assert "本机 API" in t.inner_text("#maintResult")
        t.click('#maintResult button:text("查看 JSON") >> visible=true',timeout=4000)
        t.wait_for_function("document.querySelector('#maintResult pre').textContent.includes('External change')",timeout=4000)
        t.click('[data-page=services]',timeout=4000)
        t.wait_for_selector('#maintResult button:text("重启工作台")',timeout=4000)
        t.click('#maintenance section button:text("关闭")')
        assert list((pathlib.Path(temp)/"WEX-Grid-Data"/"Exports").rglob("health.json"))
        stopped=t.evaluate("()=>api('ai',{action:'apply',port:'',enabled:false})")
        assert not stopped['active'] and stopped['port']==port
        assert t.evaluate("async id=>(await api('get_project',{project:id})).blocks.length",key)==15
        assert t.evaluate("""async()=>{
            window.chrome.webview.postMessage=()=>{};
            const result=api('list_projects').catch(e=>e.message);
            disconnectCore();
            return (await result).includes('断开') && !pending.size;
        }""")
        browser.close()
    finally:
        proc.stdin.close()
        assert proc.wait(timeout=8)==0
