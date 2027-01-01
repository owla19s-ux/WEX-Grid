"""Linux integration check. Chromium substitutes for the WebView2 message transport."""
import os, pathlib, subprocess, tempfile
from playwright.sync_api import sync_playwright

with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
    app = pathlib.Path(temp)/'app'
    app.mkdir()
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
        t.evaluate("document.querySelector('#browseFields').click()")
        t.locator('#rows summary').first.click()
        selects=t.locator('#rows details[open] select')
        assert selects.count()==5
        mode='—' if selects.first.input_value()!='—' else '●'
        selects.first.select_option(mode)
        t.locator('#rows details[open] button').first.click()
        t.wait_for_function("!document.querySelector('#rows details[open]')",timeout=4000)
        assert t.evaluate("async()=> (await api('list_fields')).fields[0].modes[0]")==mode
        t.locator('#rows summary').first.click()
        t.locator('#rows details[open] button').last.click()
        t.wait_for_function("!document.querySelector('#rows details[open]')",timeout=4000)
        t.evaluate("document.querySelector('#fieldBrowser').close()")
        for size in (500,1000):
            result=t.evaluate("""async n=>{
              const data={name:"Scale "+n,cells:[],blocks:[],layout:{},canvasLayers:Array.from({length:5},(_,i)=>({id:"s"+(i+1),name:"L"+i}))};
              for(let i=0;i<20;i++){
                const k=String.fromCharCode(65+i),layer="s"+(1+Math.floor(i/4)),bx=i%4*1700;
                data.blocks.push({id:k,name:k});
                data.layout[k]={x:bx,y:i*2000,canvas:{layer,x:bx,y:0}};
                for(let j=0;j<n/20;j++){
                  const id=k+String(j+1).padStart(3,"0"),x=bx+30+j%5*300,y=80+Math.floor(j/5)*160;
                  data.cells.push({id,name:id,file:id+".ts",dependencies:data.cells.length?[data.cells.at(-1).id]:[]});
                  data.layout[id]={x,y:y+i*2000,canvas:{layer,board:k,x,y}};
                }
              }
              const {project,revision}=await api("save_project",{data});
              await openProject(project);
              if(key!==project)throw Error("open failed");
              const times={};
              for(const m of ["atlas","stack","iso"]){
                const start=performance.now(); setMode(m);
                const nodes=document.querySelectorAll("#world .volume");
                if(nodes.length!==n+20||activeMode!==m)throw Error(m+" "+nodes.length);
                nodes[n].getBoundingClientRect();
                times[m]=Math.round(performance.now()-start)
              }
              await api("health_check",{project});
              await api("move_by_code",{project,revision,code:"A001",target:"A999"});
              const row=await api("get_project",{project,code:"A002"});
              if(row.dependencies[0]!=="A999")throw Error("stale dependency");
              return times
            }""",size)
            print(size,result,flush=True)
        browser.close()
    finally:
        proc.terminate()
        proc.wait(timeout=10)
