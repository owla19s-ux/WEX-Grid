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
        errors=[]
        t.on('pageerror',lambda e:errors.append(str(e)))
        t.wait_for_function("document.querySelector('#health').textContent.includes('可用')")
        t.screenshot(path='/tmp/entry.png')
        t.click('#homeDirs')
        t.wait_for_function("!!document.querySelector('#outputDir').value")
        t.click('#folderBox button:text("关闭")')
        t.click('#homeAI')
        t.wait_for_selector('#historyList')
        t.click('#aiInfo button:text("关闭")')
        t.click('#startBlank')
        t.fill('#titleInput','空白工程')
        t.click('#makeSubmit')
        t.click('#singleCell')
        t.click('#makeSubmit')
        assert t.locator('.board').count()==0 and t.locator('.card').count()==1
        assert t.evaluate('p.cells[0].id===p.cells[0].name')
        t.click('#singleBoard')
        t.click('#makeSubmit')
        assert t.locator('.board').count()==1
        t.click('#singleCell')
        assert t.input_value('#oneBoard')=='B'
        t.click('#makeSubmit')
        assert t.evaluate("boardOf('B001')==='B' && find('B001').name==='B001'")
        t.fill('#name','重新命名')
        t.click('#save')
        t.wait_for_function('!dirty && !!key')
        t.click('#hubToggle')
        t.click('#reload')
        t.wait_for_function('!busy && find("B001").name==="重新命名"')
        t.click('#tabHome')
        t.click('#startBlank')
        t.fill('#titleInput','自由层级验证')
        t.fill('#seedCount','3')
        t.fill('#seedNames','整体架构，功能设计，具体实现')
        t.fill('#seedBoards','2')
        t.fill('#seedItems','4')
        t.click('#makeSubmit')
        assert t.evaluate('[p.blocks.length,p.cells.length,activeMode,sheet]')==[6,24,'sheet','s1']
        t.click('#tabs button:nth-child(2)')
        t.click('#many')
        t.fill('#boardsN','0')
        t.fill('#nr','2')
        t.fill('#nc','3')
        t.click('#commitMany')
        assert t.locator('.card').count()==14
        t.click('.card[data-id=C001]')
        t.select_option('.sheetTools select','s3')
        t.click('#organize')
        t.select_option('#destLayer','s3')
        t.select_option('#destBoard','E')
        t.click('#moveForm button.primary')
        assert t.evaluate('[sheet,boardOf("C001")]')==['s3','E']
        t.click('#undo')
        assert t.evaluate('[sheet,boardOf("C001")]')==['s2','C']
        t.click('.card[data-id=C001]')
        t.click('.sheetTools button:text("进入")')
        assert t.evaluate('sheet')=='s3'
        t.click('#newSheet')
        t.fill('#titleInput','验证')
        t.click('#makeSubmit')
        t.click('#emptyAction')
        t.select_option('#how','custom')
        t.fill('#sizes','2,3,4')
        t.click('#commitMany')
        assert t.locator('.board').count()==3 and t.locator('.card').count()==9
        t.click('#tabs button:last-child')
        t.click('#sheetRows section:nth-child(4) button:nth-child(3)')
        t.click('#sheetBox button:text("关闭")')
        t.click('.board [data-op=add]')
        t.fill('#amount','3')
        t.click('#commitMany')
        assert t.locator('.card').count()==12
        t.click('#save')
        t.wait_for_function('!dirty && !!key')
        t.click('#hubToggle')
        t.click('#reload')
        t.wait_for_function('!busy && p.canvasLayers[2].name==="验证"')
        t.click('#tabs button:nth-child(3)')
        assert t.locator('.card').count()==12
        t.click('#tabHome')
        t.click('#crossDemo')
        t.wait_for_selector('.atlasSVG .volume')
        original=t.evaluate('json(p)')
        def camera(mode):
            t.click('[data-camera='+mode+']')
            assert t.evaluate("activeMode")==mode
        def trace(value):
            t.select_option('#trace',value)
            return t.locator('.mapRoute').count()
        for mode in ['atlas','stack','iso']:
            camera(mode)
            assert t.locator('.volume').count()==12
            assert trace('all')==8
            assert trace('cross')==5
            assert trace('none')==0
            trace('all')
        t.click('.volume[data-id=B002]')
        assert trace('near')==2
        assert trace('up')==2
        assert trace('down')==3
        trace('all')
        t.click('#mask')
        t.locator('#maskList input').nth(1).uncheck()
        t.click('#applyMask')
        assert t.locator('.volume').count()==8
        assert trace('cross')==0
        t.click('#resetCamera')
        t.evaluate("""()=>{for(const k of ['apart','depth']){const q=document.getElementById(k); q.value=q.max; q.dispatchEvent(new Event('input'))}}""")
        assert t.evaluate("json(p)")==original
        t.click('#resetCamera')
        camera('atlas')
        def center_of(query):
            b=t.locator(query).bounding_box()
            return (b['x']+b['width']/2,b['y']+b['height']/2)
        def drag_between(a,b):
            t.mouse.move(*a)
            t.mouse.down()
            t.mouse.move(*b,steps=5)
            t.mouse.up()
        a=center_of('.volume[data-id=A002]')
        drag_between(a,(a[0]+16,a[1]+8))
        assert t.evaluate("p.layout.A002.canvas.x")>302
        t.click('#undo')
        assert t.evaluate('json(p)')==original
        trace('none')
        drag_between(center_of('.volume[data-id=A003] .mapPort'),center_of('.volume[data-id=C001]'))
        assert t.evaluate("find('A003').dependencies.includes('C001')")
        t.click('#undo')
        assert t.evaluate('json(p)')==original
        t.click('[data-plane="0"]')
        t.click('.card[data-id=A003]')
        t.select_option('[aria-label="跳转目标编码"]','B002')
        camera('iso')
        assert t.evaluate("mapEdges.some(e=>e.type===2 && e.v==='B002')")
        t.click('#tabHome')
        t.click('#template')
        t.wait_for_selector('.layer[data-id=C]')
        t.screenshot(path='/tmp/layers.png')
        t.dblclick('.layer[data-id=C] strong')
        t.wait_for_selector('#detailBox[open]')
        t.click('#closeDetails')
        t.click('.layer[data-id=C] .foot')
        assert t.locator('.layer').count()==2
        pos=t.locator('.layer[data-id=CA]').bounding_box()
        t.mouse.move(pos['x']+28,pos['y']+25)
        t.mouse.down()
        t.mouse.move(pos['x']+45,pos['y']+65,steps=6)
        t.mouse.up()
        cy=t.evaluate("p.layout.CA.level.y")
        assert cy>0
        t.click('#undo')
        assert t.evaluate("activeMode==='level'&&scope==='C'")
        t.click('#redo')
        t.click('.layer[data-id=CA] .foot')
        t.click('.layer[data-id=CA001]')
        assert 'CA001' in t.inner_text('#detail')
        t.screenshot(path='/tmp/filedesign.png')
        t.click('#save')
        t.wait_for_function('!dirty')
        current=t.evaluate("key")
        request=urllib.request.Request(url+'/api/get_design',json.dumps(dict(project=current,code='CA001')).encode(),{'Content-Type':'application/json'})
        design=json.load(urllib.request.urlopen(request))
        assert [x['id'] for x in design['parents']]==['C','CA']
        assert design['constraints'][0]['id']=='R1' and 'layout' not in design['project']
        assert design['main']['links']['CA002']['target']=='resolve(id)'
        assert [x['id'] for x in design['dependencies']]==['CA002','D001']
        t.click('#tabHome')
        t.click('#homeAI')
        t.wait_for_function("document.querySelector('#historyList').textContent.includes('get_design')")
        t.click('#aiInfo button:text("关闭")')
        t.click(f'[data-key={current}] .openProject')
        assert t.evaluate("scope==='CA'&&sel==='CA001'&&!dirty")
        t.evaluate("enter('')")
        t.click('.layer[data-id=C] .foot')
        assert t.evaluate("frames.CA.y")==cy
        t.click('#tabHome')
        t.click('[data-key=demo] .openProject')
        t.wait_for_selector('.layer')
        t.select_option('#viewMode','all')
        # Pause one poll while the user switches projects.
        t.evaluate("""()=>{const orig=window.fetch;window.fetch=async(...args)=>{
            if(args[0]==='/api/project_revision'){
              window.fetch=orig;await new Promise(r=>window.release=r)
            }return orig(...args)
        };load(key)}""")
        t.click('#hubToggle')
        t.select_option('#projects','other')
        t.evaluate('release()')
        t.wait_for_function("key==='other'&&!busy")
        t.select_option("#viewMode","all")
        t.click('.card[data-id="AB002"]')
        assert '依赖文件' in t.inner_text('#readyStatus')
        t.fill('#requirements','changed')
        # A slow save must not clear edits made through undo or a second shortcut.
        t.evaluate("""()=>{const orig=window.fetch;window.fetch=async(...args)=>{
            if(args[0]==='/api/save_project'){
              window.fetch=orig;await new Promise(r=>window.finishSave=r)
            }return orig(...args)
        }}""")
        t.press('#requirements','Control+s')
        t.wait_for_function('!!window.finishSave')
        t.keyboard.press('Control+z')
        assert t.evaluate("find('AB002').requirements")=='changed'
        assert t.evaluate("document.querySelector('#tools').inert")
        t.evaluate('finishSave()')
        t.wait_for_function('!dirty && !document.querySelector("main").inert')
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
        t.click('#hubToggle')
        t.click('#sceneOpen')
        t.select_option('#scopeType','task')
        t.click('#sceneDownload')
        t.wait_for_timeout(400)
        exported=list((root/'WEX-Grid-Data'/'Exports').rglob('*.json'))
        assert len(exported)==1 and json.loads(exported[0].read_text())['readiness']['ready']
        t.click('#sceneBox button:text("关闭")')
        t.click('#tabNew')
        t.fill('#titleInput','New project')
        t.click('#makeSubmit')
        t.click('#save')
        t.wait_for_function("!dirty&&key&&key===document.querySelector('#projects').value")
        assert t.inner_text('#projects option:checked')=='New project'
        t.click('#hubToggle')
        t.click('#folderButton')
        t.wait_for_function("document.getElementById('projectDir').value.length>0")
        assert pathlib.Path(t.input_value('#projectDir'))==projects
        t.click('#folderBox button:text("关闭")')
        t.select_option('#viewMode','all')
        t.click('#emptyAction')
        t.fill('#titleInput','身份服务')
        t.click('#makeSubmit')
        t.click('.board [data-op=add]')
        t.fill('#batchInput','登录\n注册\n密码验证\n用户资料')
        t.click('#makeSubmit')
        first = t.locator('.card[data-id=A001]')
        second = t.locator('.card[data-id=A002]')
        first.locator('.port').drag_to(second,steps=6)
        t.fill('#A002-target','register()')
        assert t.evaluate('p.cells[0].links.A002.target')=='register()'
        t.click('#undo')
        t.click('#undo')
        assert t.evaluate('depList(p.cells[0]).length')==0
        t.click('#redo')
        t.click('#redo')
        assert t.evaluate('p.cells[0].links.A002.target')=='register()'
        line = t.locator('.edge').bounding_box()
        t.mouse.click(line['x']+line['width']/2,line['y']+line['height']/2,button='right')
        t.wait_for_selector('#mouseMenu:popover-open')
        t.click('#mouseMenu button:text("查看连接契约")')
        t.wait_for_selector('#A002-target')
        first.click()
        second.click(modifiers=['Shift'])
        assert t.evaluate('selection.size')==2
        second.click(button='right')
        assert t.is_visible('#mouseMenu button:text("顶对齐")')
        t.mouse.click(4,75)
        assert t.evaluate('selection.size')==2
        old=t.evaluate('[p.layout.A001.x,p.layout.A002.x]')
        def move(el):
            box=el.bounding_box()
            t.mouse.move(box['x']+45,box['y']+16)
            t.mouse.down()
            t.mouse.move(box['x']+63,box['y']+36,steps=5)
            t.mouse.up()
        move(second)
        new=t.evaluate('[p.layout.A001.x,p.layout.A002.x]')
        assert new[0]>old[0] and new[1]-old[1]==new[0]-old[0]
        move(t.locator('.boardHead'))
        assert t.evaluate('p.layout.A001.x')>new[0]
        t.click('[data-op=fold]')
        assert t.locator('.card').count()==0
        t.click('[data-op=fold]')
        assert t.locator('.card').count()==4
        t.click('[data-op=add]')
        t.fill('#batchInput','\n'.join('文件'+str(i) for i in range(36)))
        t.click('#makeSubmit')
        t.select_option('#layoutMode','grid')
        t.click('#tree [data-id=A038]')
        assert t.evaluate('z')>=.8
        t.click('#plus')
        z=t.evaluate('z')
        t.click('#tree [data-id=A012]')
        assert t.evaluate('z')==z
        t.select_option('#viewMode','overview')
        assert t.locator('.card').count()==0
        t.select_option('#viewMode','all')
        assert t.locator('.card').count()==40
        t.click('#hubToggle')
        t.click('header button:text("约束")')
        t.click('#newRule')
        t.fill('#rulesList textarea','使用本地数据')
        t.click('#applyRules')
        t.click('#save')
        t.wait_for_function('!dirty')
        t.click('#tabHome')
        t.fill('#searchHome','New project')
        t.click('.openProject')
        t.wait_for_selector('.board')
        t.select_option('#viewMode','all')
        assert t.evaluate('p.constraints[0].content')=='使用本地数据'
        assert t.evaluate('p.cells[0].links.A002.target')=='register()'
        assert t.evaluate("""()=>{
          for(const links of [null, [], {A002:"bad"}, {A002:[]}]) {
            const q=structuredClone(p);
            q.cells[0].links=links;
            try {verify(q); return false} catch(e) {
              if(!e.message.includes('连接契约')) throw e
            }
          }
          verify(p);
          return true
        }""")
        assert not errors,errors
        browser.close()
    finally:
        server.terminate()
        server.wait()
