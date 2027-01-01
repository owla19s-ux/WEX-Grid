# Run with Go, NSIS and .NET Framework 4.8 installed, from Windows PowerShell.
$ErrorActionPreference='Stop'
Set-Location "$PSScriptRoot\.."
$b=Join-Path $env:TEMP ("grid-build-"+[guid]::NewGuid())
$app="$b\app"
New-Item -ItemType Directory -Path $app | Out-Null
$v="1.0.2903.40"
Invoke-WebRequest "https://api.nuget.org/v3-flatcontainer/microsoft.web.webview2/$v/microsoft.web.webview2.$v.nupkg" -OutFile "$b\sdk.zip"
Expand-Archive "$b\sdk.zip" "$b\sdk"
Copy-Item "$b\sdk\lib\net462\Microsoft.Web.WebView2.Core.dll","$b\sdk\lib\net462\Microsoft.Web.WebView2.WinForms.dll","$b\sdk\build\native\x64\WebView2Loader.dll","$b\sdk\LICENSE.txt" $app
[IO.File]::WriteAllBytes("$b\grid.ico",[Convert]::FromBase64String((Get-Content -Raw desktop/icon.b64)))
$env:GOARCH='amd64'
go build -trimpath -ldflags="-s -w" -o "$app\GridCore.exe" .
if($LASTEXITCODE){throw "Go build failed"}
& "$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /codepage:65001 /target:winexe /platform:x64 /optimize+ /win32icon:"$b\grid.ico" /r:System.Windows.Forms.dll /r:System.Drawing.dll /r:"$app\Microsoft.Web.WebView2.Core.dll" /r:"$app\Microsoft.Web.WebView2.WinForms.dll" /resource:index.html,ui /out:"$app\WEX-Grid.exe" desktop/Program.cs
if($LASTEXITCODE){throw "C# build failed"}
& "${env:ProgramFiles(x86)}\NSIS\makensis.exe" /INPUTCHARSET UTF8 "/DAPP=$app" "/DOUT=$PWD\WEX-Grid-0.6.2-Setup-x64.exe" desktop/setup.nsi
if($LASTEXITCODE){throw "NSIS build failed"}
