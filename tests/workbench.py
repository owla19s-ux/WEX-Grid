"""Exercise 3.1 using real mouse events in the standalone workbench."""
from pathlib import Path
from playwright.sync_api import sync_playwright

with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    t=browser.new_page(viewport={'width':1366,'height':768})
    t.set_default_timeout(3500)
    errors=[]
    t.on('pageerror',lambda e:(errors.append(str(e)),print(e)))
    t.set_content(Path('index.html').read_text())
    t.click('#wexDemo')
    def menu(selector, label):
        t.click(selector,button='right')
        t.wait_for_selector('#mouseMenu:popover-open')
        assert label in t.inner_text('#mouseMenu'),t.inner_text('#mouseMenu')
        t.mouse.click(6,60)
    def drag(x,y,dx,dy,button='left'):
        t.mouse.move(x,y)
        t.mouse.down(button=button)
        t.mouse.move(x+dx,y+dy,steps=6)
        t.mouse.up(button=button)
    assert t.locator('#canvas').bounding_box()['height']>620
    before=t.evaluate("json(p)")
    t.click('[data-camera=iso]')
    t.mouse.click(264,156,button='right')
    t.wait_for_selector('#mouseMenu:popover-open')
    t.screenshot(path='/tmp/menu31.png')
    t.mouse.click(255,153)
    old=t.evaluate('viewAngles.iso.slice()')
    drag(270,160,120,42,'right')
    assert not t.is_visible('#mouseMenu') and old!=t.evaluate('viewAngles.iso')
    menu('#tabs button:first-child','重命名')
    menu('#tree [data-id=A]','新建子板块')
    t.click('#tabs button:first-child')
    assert t.locator('#tree .treeLevel').count()==5
    t.fill('#treeSearch','G003')
    assert t.locator('#tree [data-id=G003]').is_visible()
    t.click('#tree [data-id=G003]')
    assert t.evaluate("sel==='G003' && sheet===layerOf(sel)")
    t.fill('#treeSearch','')
    t.click('#tabs button:first-child')
    c='.card[data-id=A001]'
    menu(c,'移动到')
    t.click(c,button='right')
    t.click('#mouseMenu button:text("复制文件设计")')
    assert t.evaluate("p.cells.length===61 && !find(sel).file")
    t.click('#undo')
    t.evaluate('fit()')
    assert t.evaluate('json(p)')==before
    t.dblclick(c)
    t.wait_for_selector('#detailBox[open] #requirements')
    t.click('#closeDetails')
    t.click('[data-work=browse]')
    box=t.locator(c).bounding_box()
    drag(box['x']+20,box['y']+20,44,39)
    assert t.evaluate('json(p)')==before
    t.click(c,button='right')
    assert t.is_disabled('#mouseMenu button:text("删除")')
    t.mouse.click(256,153)
    t.click('[data-work=focus]')
    assert t.locator('#canvas').bounding_box()['width']>=1360
    t.click('[data-work=edit]')
    for grip,dx in [('#leftGrip',32),('#handle',-28)]:
        b=t.locator(grip).bounding_box()
        w=t.locator('#canvas').bounding_box()['width']
        drag(b['x']+2,b['y']+25,dx,0)
        assert t.locator('#canvas').bounding_box()['width']<w
    assert t.evaluate('json(p)')==before
    assert not errors, errors
    print('workbench pass')
    browser.close()
