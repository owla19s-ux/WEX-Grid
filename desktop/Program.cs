using System;
using System.IO;
using System.Text;
using System.Drawing;
using System.Diagnostics;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

class GridWindow : Form {
    const string Key=@"Local\WEXGrid.Desktop";
    readonly WebView2 web=new WebView2 {Dock=DockStyle.Fill};
    readonly NotifyIcon tray=new NotifyIcon();
    const string PageUrl="https://wex-grid.invalid/index.html";
    readonly Label banner=new Label{Dock=DockStyle.Top,Height=52,TextAlign=ContentAlignment.MiddleCenter,BackColor=Color.AliceBlue};
    readonly System.Windows.Forms.Timer deadline=new System.Windows.Forms.Timer{Interval=20000};
    static readonly string log=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"WEX-Grid","startup.log");
    bool pageLoaded, replied, failed;
    string stage;
    void Status(string text){
        stage=text;
        banner.Text=text;
        try{
            Directory.CreateDirectory(Path.GetDirectoryName(log));
            if(File.Exists(log)&&new FileInfo(log).Length>128000)File.Delete(log);
            File.AppendAllText(log,DateTime.Now.ToString("s")+" "+text+Environment.NewLine);
        }catch(IOException){}catch(UnauthorizedAccessException){}
    }
    void Problem(string text){
        if(closing)return;
        failed=true;deadline.Stop();
        banner.Visible=true;
        Status(text+"。请从托盘重启。日志："+log);
    }
    void CheckReady(){
        if(!failed&&!ready&&pageLoaded&&replied){
            ready=true;deadline.Stop();Status("工作台与后台连接正常");banner.Visible=false;
        }
    }
    Process core;
    StreamWriter input;
    bool closing, restart, ready, quitting;
    static readonly string root=AppDomain.CurrentDomain.BaseDirectory;
    [STAThread] static void Main(){
        bool first;
        bool again=false;
        using(var mutex=new Mutex(true,Key,out first))
        using(var signal=new EventWaitHandle(false,EventResetMode.AutoReset,Key+".Open")){
            if(!first){signal.Set();return;}
            Application.EnableVisualStyles();
            using(var stop=new EventWaitHandle(false,EventResetMode.AutoReset,Key+".Upgrade"))
            using(var win=new GridWindow()){
                var handle=win.Handle;
                var wait=ThreadPool.RegisterWaitForSingleObject(signal,(s,t)=>{if(!win.closing)win.BeginInvoke(new Action(win.Open));},null,-1,false);
                var upgrade=ThreadPool.RegisterWaitForSingleObject(stop,(s,t)=>{
                    if(!win.closing)win.BeginInvoke(new Action(()=>{win.Open();win.Quit(false);}));
                },null,-1,false);
                Application.Run(win);
                upgrade.Unregister(null);
                wait.Unregister(null);
                again=win.restart;
            }
            mutex.ReleaseMutex();
        }
        if(again)Process.Start(Application.ExecutablePath);
    }
    void Open(){
        Show();if(WindowState==FormWindowState.Minimized)WindowState=FormWindowState.Normal;
        Activate();
    }
    void ClickButton(string id){
        Open();
        if(ready)web.CoreWebView2.ExecuteScriptAsync("if(!document.querySelector('dialog[open]'))document.getElementById('"+id+"').click()");
    }
    async void Quit(bool again){
        if(quitting||closing)return;
        quitting=true;
        try{await ConfirmQuit(again);}finally{quitting=false;}
    }
    async Task ConfirmQuit(bool again){
        if(closing)return;
        if(ready){
            try{
                var state=await web.CoreWebView2.ExecuteScriptAsync("document.getElementById('projectBar').inert ? 2 : (hasDrafts() || !!document.querySelector('dialog[open]') ? 1 : 0)");
                if(state=="2"){MessageBox.Show("正在读写工程，请稍后再退出。");return;}
                if(state!="0"
                    &&MessageBox.Show("可能有未保存的内容，仍要退出工作台和后台服务？","WEX-Grid",MessageBoxButtons.YesNo)!=DialogResult.Yes)return;
            }catch{if(MessageBox.Show("无法确认保存状态，仍退出？","WEX-Grid",MessageBoxButtons.YesNo)!=DialogResult.Yes)return;}
        }
        closing=true;restart=again;Close();
    }
    GridWindow(){
        Text="WEX-Grid 3.1";Width=1420;Height=890;StartPosition=FormStartPosition.CenterScreen;
        Controls.Add(web);
        Controls.Add(banner);
        Status("3.1 正在启动 WebView2");
        deadline.Tick+=(s,e)=>{
            deadline.Stop();
            banner.Text="等待超时："+stage+"。可从托盘重启。日志："+log;
            Status(banner.Text);
        };
        deadline.Start();
        var menu=new ContextMenuStrip();
        menu.Items.Add("打开工作台",null,(s,e)=>Open());
        menu.Items.Add("本机 AI 接入",null,(s,e)=>ClickButton("homeAI"));
        menu.Items.Add("远程访问",null,(s,e)=>ClickButton("remoteButton"));
        menu.Items.Add("工程与输出目录",null,(s,e)=>ClickButton("folderButton"));
        menu.Items.Add("重启",null,(s,e)=>Quit(true));
        menu.Items.Add("退出并停止后台",null,(s,e)=>Quit(false));
        Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        tray.Icon=Icon;tray.Text=Text;tray.ContextMenuStrip=menu;
        tray.DoubleClick+=(s,e)=>Open();tray.Visible=true;
        FormClosing+=(s,e)=>{
            if(!closing&&e.CloseReason==CloseReason.UserClosing){
                e.Cancel=true;Hide();tray.ShowBalloonTip(2500,Text,"后台仍在运行。双击托盘图标打开，右键可退出。",ToolTipIcon.Info);
            }
        };
        FormClosed+=(s,e)=>{
            closing=true;deadline.Dispose();tray.Dispose();
            if(input!=null){
                try{
                    input.Close();
                    if(!core.WaitForExit(6000)){
                        restart=false;
                        MessageBox.Show("后台尚未退出，已取消重启。程序将等待当前写入结束，请勿强制关闭。");
                        core.WaitForExit();
                    }
                }catch(Exception ex){restart=false;MessageBox.Show("后台退出确认失败："+ex.Message);}
            }
        };
        Shown+=Start;
    }
    async void Start(object sender,EventArgs args){
        try{
            var env=await CoreWebView2Environment.CreateAsync(null,Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"WEX-Grid","WebView"));
            if(closing)return;
            Status("正在初始化窗口 "+env.BrowserVersionString);
            await web.EnsureCoreWebView2Async(env);
            if(closing)return;
            var view=web.CoreWebView2;
            view.Settings.AreDevToolsEnabled=false;
            // The workbench handles contextmenu except in editable text controls.
            view.Settings.AreDefaultContextMenusEnabled=true;
            view.Settings.AreBrowserAcceleratorKeysEnabled=false;
            view.NewWindowRequested+=(s,e)=>e.Handled=true;
            view.NavigationStarting+=(s,e)=>{if(e.Uri!=PageUrl||pageLoaded)e.Cancel=true;};
            view.ProcessFailed+=(s,e)=>{
                if(e.ProcessFailedKind==CoreWebView2ProcessFailedKind.BrowserProcessExited||
                   e.ProcessFailedKind==CoreWebView2ProcessFailedKind.RenderProcessExited)
                    Problem("WebView2 进程异常 "+e.ProcessFailedKind);
            };
            view.NavigationCompleted+=async (s,e)=>{
                if(closing||pageLoaded)return;
                if(!e.IsSuccess){Problem("首页加载失败 "+e.WebErrorStatus);return;}
                try{
                    var ok=await view.ExecuteScriptAsync("document.documentElement.dataset.boot==='ok' && !!document.getElementById('home') && document.body.clientWidth>0");
                    if(closing)return;
                    if(ok!="true"){Problem("工作台脚本未完成初始化");return;}
                    pageLoaded=true;
                    Status("首页已加载，正在确认后台连接");
                    CheckReady();
                }catch(Exception ex){Problem("页面检查失败 "+ex.GetType().Name);}
            };
            var utf=new UTF8Encoding(false);
            Status("正在启动 GridCore");
            core=Process.Start(new ProcessStartInfo(Path.Combine(root,"GridCore.exe"),"--desktop"){
                WorkingDirectory=root,UseShellExecute=false,CreateNoWindow=true,
                RedirectStandardInput=true,RedirectStandardOutput=true,StandardOutputEncoding=utf
            });
            input=new StreamWriter(core.StandardInput.BaseStream,utf){AutoFlush=true};
            view.WebMessageReceived+=(s,e)=>{
                if(closing||e.Source!=PageUrl)return;
                try{
                    var message=e.TryGetWebMessageAsString();
                    if(message=="grid:quit"||message=="grid:restart"){
                        BeginInvoke(new Action(()=>Quit(message=="grid:restart")));return;
                    }
                    if(message=="grid:connected"){replied=true;CheckReady();return;}
                    input.WriteLine(message);
                }
                catch(Exception ex){Problem("无法写入后台 "+ex.GetType().Name);}
            };
            input.WriteLine("{\"Action\":\"watch\"}");
            ReadCore();
            byte[] html;
            using(var sr=new StreamReader(typeof(GridWindow).Assembly.GetManifestResourceStream("ui"),utf))
                html=utf.GetBytes(sr.ReadToEnd().Replace("<html lang=\"zh-CN\">","<html lang=\"zh-CN\" data-desktop>"));
            view.AddWebResourceRequestedFilter("*",CoreWebView2WebResourceContext.All);
            view.WebResourceRequested+=(s,e)=>{
                if(e.Request.Uri==PageUrl && e.ResourceContext==CoreWebView2WebResourceContext.Document){
                    Status("已提供内嵌首页，正在启动脚本");
                    e.Response=env.CreateWebResourceResponse(new MemoryStream(html,false),200,"OK",
                        "Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store\r\nX-Frame-Options: DENY");
                }else e.Response=env.CreateWebResourceResponse(null,404,"Not Found","");
            };
            Status("正在打开内嵌首页");
            view.Navigate(PageUrl);
        }catch(Exception ex){
            Status("启动失败 "+ex.GetType().Name+" "+ex.HResult);
            MessageBox.Show(ex.Message+"\n请检查 Microsoft Edge WebView2 Runtime 和安装目录。","WEX-Grid 启动失败");
            closing=true;Close();
        }
    }
    async void ReadCore(){
        try{
            while(!closing){
                var msg=await core.StandardOutput.ReadLineAsync();
                if(msg==null)break;
                if(!closing){web.CoreWebView2.PostWebMessageAsString(msg);}
            }
        }catch(Exception ex){if(!closing)MessageBox.Show(ex.Message);}
        if(!closing){Problem("后台断开，请先复制未保存内容");try{await web.CoreWebView2.ExecuteScriptAsync("disconnectCore()");}catch(Exception ex){Status("后台断开，页面无法响应 "+ex.GetType().Name);}}
    }
}
