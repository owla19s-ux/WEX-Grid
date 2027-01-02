from playwright.sync_api import sync_playwright
from pathlib import Path
with sync_playwright() as pw:
    b=pw.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    t=b.new_page(viewport={'width':1100,'height':700})
    t.set_default_timeout(4000)
    t.on('dialog',lambda d:d.accept())
    t.on('pageerror',lambda e:print(e))
    t.route("http://127.0.0.1:8765/",lambda r:r.fulfill(body=Path("index.html").read_text(),content_type="text/html; charset=utf-8"))
    t.route("http://127.0.0.1:8765/api/*",lambda r:r.fulfill(json=[]))
    t.goto("http://127.0.0.1:8765/")
    t.evaluate("""()=>{
        Object.defineProperty(navigator,'clipboard',{value:{writeText:async x=>window.copied=x}});
        window.historyRemote=[];
        let grants={};
        api=async(op,a)=>{
          if(op==='project_index')return [{project:'p123',name:'Demo'}];
          if(op==='copy_remote_key' && a.id==='key:Muse')return 'stored-key';
          if(op!=='remote')return [];
          historyRemote.push(a);
          if(a.action==='grant')grants['key:'+a.name]={write:a.write};
          if(a.action==='revoke')delete grants[a.ip];
          return {network:a.action==='scan'?{self:'100.64.1.1',devices:[]}:null,grants,url:Object.keys(grants).length?'http://100.64.1.1:21001':'',token:['grant','rotate'].includes(a.action)?a.action:null}
        };
    }""")
    t.click('#homeRemote')
    t.fill('#grantName','Muse')
    t.select_option('#grantProject','p123')
    assert t.is_checked('#relayClient')
    t.check('#autoTail')
    t.click('#grant')
    t.wait_for_selector('#secret')
    assert t.evaluate("historyRemote.find(x=>x.action==='grant').project")=='p123'
    assert t.input_value('#secret')=='grant'
    t.click('#copyIssuedKey')
    assert t.evaluate('copied')=='grant'
    t.evaluate("copyRemoteKey('key:Muse')")
    assert t.evaluate('copied')=='stored-key'
    assert t.evaluate("historyRemote.find(x=>x.action==='grant').port")=='auto'
    assert t.locator('#remoteBox').evaluate('el=>el.scrollWidth<=el.clientWidth+1')
    t.click('#remoteCopy')
    assert t.evaluate("JSON.parse(copied).mcpServers['wex-grid']")=={'url':'http://100.64.1.1:21001/mcp','headers':{'Authorization':'Bearer grant'}}
    t.click('#grants button:text("换密钥")')
    assert t.input_value('#secret')=='rotate'
    t.click('#grants button:text("撤销")')
    assert t.locator('#grants section').count()==0
    t.fill('#grantName','muse')
    assert t.is_checked('#relayClient')
    t.fill('#grantName','different')
    assert t.is_checked('#relayClient')
    t.select_option('#authScope','device')
    assert t.is_visible('#peer') and not t.is_visible('#grantName')
    t.reload()
    t.click('#homeRemote')
    t.fill('#grantName','Muse')
    assert t.is_checked('#relayClient')
    assert t.evaluate("localStorage.getItem('grid.relay.v1.muse')")== 'on'
    print("remote panel pass")
    b.close()
