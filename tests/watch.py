"""Exercise unsolicited desktop messages interleaved with request/reply IPC."""
import json, os, pathlib, socket, subprocess, tempfile, urllib.request, select

with tempfile.TemporaryDirectory() as home:
    app = pathlib.Path(home) / "app"
    app.mkdir()
    subprocess.run(["go","build","-o",app/"core","."],check=True)
    (app/"wex-ai.json").write_text('{"Enabled":false,"Port":8765}')
    proc=subprocess.Popen([app/"core","--desktop"],cwd=app,env=dict(os.environ,HOME=home),
        stdin=subprocess.PIPE,stdout=subprocess.PIPE,bufsize=0)
    def send(op,**data):
        proc.stdin.write((json.dumps(dict(id=1,action=op,body=json.dumps(data)))+"\n").encode())
    def receive():
        assert select.select([proc.stdout],[],[],3)[0],"no notification"
        return json.loads(proc.stdout.readline())
    try:
        send("watch")
        send("ai")
        assert not receive()["result"]["active"]
        send("ai",action="apply",enabled=True,port="auto")
        port=receive()["result"]["port"]
        def call(tool,**args):
            req=urllib.request.Request(f"http://127.0.0.1:{port}/api/"+tool,json.dumps(args).encode(),{"Content-Type":"application/json"})
            with urllib.request.urlopen(req,timeout=3) as res:
                return json.load(res)
        project=call("save_project",data=dict(name="watch",cells=[],blocks=[dict(id="A",name="new")]))["project"]
        assert receive()=={"event":"saved"}
        revision=call("get_by_code",project=project,code="A")["revision"]
        call("update_by_code",project=project,code="A",revision=revision,changes=dict(name="changed"))
        assert receive()=={"event":"saved"}
        send("project_index")
        assert any(row["project"]==project for row in receive()["result"])
    finally:
        proc.stdin.close()
        assert proc.wait(timeout=8)==0
