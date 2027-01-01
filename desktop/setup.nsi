Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
Name "WEX-Grid 0.7.0"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\WEX-Grid"
RequestExecutionLevel user
SetCompressor /SOLID lzma
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\WEX-Grid"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
!define MUI_DIRECTORYPAGE_TEXT_TOP "选择 WEX-Grid 的安装位置。请选择当前账户可写的独立文件夹。工程、输出和备份目录可在工作台中设置。"
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE CheckDirectory
!insertmacro MUI_PAGE_DIRECTORY
!define MUI_FINISHPAGE_RUN "$INSTDIR\WEX-Grid.exe"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!macro guard
 retry:
 System::Call 'kernel32::OpenMutexW(i 0x100000,i 0,w "Local\WEXGrid.Desktop") p.r0'
 StrCmp $0 0 done
 System::Call 'kernel32::CloseHandle(p r0)'
 MessageBox MB_OKCANCEL|MB_DEFBUTTON2 "检测到 WEX-Grid 正在运行。保存工程后点确定，请求工作台正常退出。" /SD IDCANCEL IDCANCEL cancel
 System::Call 'kernel32::OpenEventW(i 2,i 0,w "Local\WEXGrid.Desktop.Upgrade") p.r1'
 StrCmp $1 0 manual
 System::Call 'kernel32::SetEvent(p r1)'
 System::Call 'kernel32::CloseHandle(p r1)'
 StrCpy $2 0
 again:
 Sleep 250
 System::Call 'kernel32::OpenMutexW(i 0x100000,i 0,w "Local\WEXGrid.Desktop") p.r0'
 StrCmp $0 0 done
 System::Call 'kernel32::CloseHandle(p r0)'
 IntOp $2 $2 + 1
 IntCmp $2 60 manual again manual
 manual:
 MessageBox MB_RETRYCANCEL "工作台仍在运行。请从托盘退出并停止后台，再点重试。" /SD IDCANCEL IDRETRY retry
 cancel:
 Abort
 done:
!macroend
Function CheckDirectory
 ReadRegStr $0 HKCU "${KEY}" "InstallLocation"
 StrCmp $0 "" 0 known
 ReadRegStr $1 HKCU "${KEY}" "DisplayIcon"
 StrCmp $1 "$LOCALAPPDATA\Programs\WEX-Grid\WEX-Grid.exe" 0 fresh
 StrCpy $0 "$LOCALAPPDATA\Programs\WEX-Grid"
 known:
 StrCmp $0 "$INSTDIR" writable
 IfFileExists "$0\WEX-Grid.exe" 0 fresh
 MessageBox MB_OK "已有安装位于 $0。若需换位置，请先卸载旧程序，再选择新目录。工程数据会保留。"
 Abort
 fresh:
 IfFileExists "$INSTDIR\*.*" 0 writable
 FindFirst $1 $2 "$INSTDIR\*.*"
 loop:
 StrCmp $2 "" clean
 StrCmp $2 "." next
 StrCmp $2 ".." next
 StrCmp $2 "wex-folders.json" next
 StrCmp $2 "wex-ai.json" next
 StrCmp $2 "wex-remote.json" next
 StrCmp $2 "wex-modes.json" next
 FindClose $1
 MessageBox MB_OK "请选择空文件夹，避免覆盖其他文件。"
 Abort
 next:
 FindNext $1 $2
 Goto loop
 clean:
 FindClose $1
 writable:
 ClearErrors
 CreateDirectory "$INSTDIR"
 IfErrors denied
 GetTempFileName $0 "$INSTDIR"
 IfErrors denied
 Delete "$0"
 Return
 denied:
 MessageBox MB_OK "此目录不可写，请选择当前账户可写的目录。"
 Abort
FunctionEnd
Function .onInit
 ${IfNot} ${RunningX64}
 MessageBox MB_OK "需要 Windows x64"
 Abort
 ${EndIf}
 !insertmacro guard
FunctionEnd
Function un.onInit
 !insertmacro guard
FunctionEnd
Section
 SetOutPath "$INSTDIR"
 File "${APP}/WEX-Grid.exe"
 File "${APP}/GridCore.exe"
 File "${APP}/Microsoft.Web.WebView2.Core.dll"
 File "${APP}/Microsoft.Web.WebView2.WinForms.dll"
 File "${APP}/WebView2Loader.dll"
 File "${APP}/LICENSE.txt"
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 CreateShortcut "$DESKTOP\WEX-Grid.lnk" "$INSTDIR\WEX-Grid.exe"
 CreateShortcut "$SMPROGRAMS\WEX-Grid.lnk" "$INSTDIR\WEX-Grid.exe"
 WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
 WriteRegStr HKCU "${KEY}" "DisplayName" "WEX-Grid"
 WriteRegStr HKCU "${KEY}" "DisplayVersion" "0.7.0"
 WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\WEX-Grid.exe"
 WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
SectionEnd
Section "Uninstall"
 Delete "$DESKTOP\WEX-Grid.lnk"
 Delete "$SMPROGRAMS\WEX-Grid.lnk"
 DeleteRegKey HKCU "${KEY}"
 Delete "$INSTDIR\WEX-Grid.exe"
 Delete "$INSTDIR\GridCore.exe"
 Delete "$INSTDIR\Microsoft.Web.WebView2.Core.dll"
 Delete "$INSTDIR\Microsoft.Web.WebView2.WinForms.dll"
 Delete "$INSTDIR\WebView2Loader.dll"
 Delete "$INSTDIR\LICENSE.txt"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
SectionEnd
