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
    Process core;
    StreamWriter input;
    bool closing, restart, ready;
    static readonly string root=AppDomain.CurrentDomain.BaseDirectory;
    [STAThread] static void Main(){
        bool first;
        bool again=false;
        using(var mutex=new Mutex(true,Key,out first))
        using(var signal=new EventWaitHandle(false,EventResetMode.AutoReset,Key+".Open")){
            if(!first){signal.Set();return;}
            Application.EnableVisualStyles();
            using(var win=new GridWindow()){
                var handle=win.Handle;
                var wait=ThreadPool.RegisterWaitForSingleObject(signal,(s,t)=>{if(!win.closing)win.BeginInvoke(new Action(win.Open));},null,-1,false);
                Application.Run(win);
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
        if(closing)return;
        if(ready){
            try{
                if(await web.CoreWebView2.ExecuteScriptAsync("dirty || !!document.querySelector('dialog[open]')")!="false"
                    &&MessageBox.Show("可能有未保存的内容，仍要退出工作台和后台服务？","WEX-Grid",MessageBoxButtons.YesNo)!=DialogResult.Yes)return;
            }catch{if(MessageBox.Show("无法确认保存状态，仍退出？","WEX-Grid",MessageBoxButtons.YesNo)!=DialogResult.Yes)return;}
        }
        closing=true;restart=again;Close();
    }
    GridWindow(){
        Text="WEX-Grid 0.6.0";Width=1420;Height=890;StartPosition=FormStartPosition.CenterScreen;
        Controls.Add(web);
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
            closing=true;tray.Dispose();
            if(input!=null){try{input.Close();core.WaitForExit(6000);}catch{}}
        };
        Shown+=Start;
    }
    async void Start(object sender,EventArgs args){
        try{
            var env=await CoreWebView2Environment.CreateAsync(null,Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"WEX-Grid","WebView"));
            await web.EnsureCoreWebView2Async(env);
            var view=web.CoreWebView2;
            view.Settings.AreDevToolsEnabled=false;
            view.Settings.AreDefaultContextMenusEnabled=false;
            view.Settings.AreBrowserAcceleratorKeysEnabled=false;
            view.NewWindowRequested+=(s,e)=>e.Handled=true;
            view.NavigationStarting+=(s,e)=>{if(e.Uri!="about:blank")e.Cancel=true;};
            var utf=new UTF8Encoding(false);
            core=Process.Start(new ProcessStartInfo(Path.Combine(root,"GridCore.exe"),"--desktop"){
                WorkingDirectory=root,UseShellExecute=false,CreateNoWindow=true,
                RedirectStandardInput=true,RedirectStandardOutput=true,StandardOutputEncoding=utf
            });
            input=new StreamWriter(core.StandardInput.BaseStream,utf){AutoFlush=true};
            view.WebMessageReceived+=(s,e)=>{
                if(closing||e.Source!="about:blank")return;
                try{input.WriteLine(e.TryGetWebMessageAsString());}
                catch(Exception ex){MessageBox.Show(ex.Message);}
            };
            ReadCore();
            using(var sr=new StreamReader(typeof(GridWindow).Assembly.GetManifestResourceStream("ui"),utf))
                view.NavigateToString(sr.ReadToEnd().Replace("<html lang=\"zh-CN\">","<html lang=\"zh-CN\" data-desktop>"));
            ready=true;
        }catch(Exception ex){
            MessageBox.Show(ex.Message+"\n请检查 Microsoft Edge WebView2 Runtime 和安装目录。","WEX-Grid 启动失败");
            closing=true;Close();
        }
    }
    async void ReadCore(){
        try{
            while(!closing){
                var msg=await core.StandardOutput.ReadLineAsync();
                if(msg==null)break;
                if(!closing)web.CoreWebView2.PostWebMessageAsString(msg);
            }
        }catch(Exception ex){if(!closing)MessageBox.Show(ex.Message);}
        if(!closing){Open();MessageBox.Show("后台已停止。请先复制未保存的内容，再从托盘重启。");}
    }
}
