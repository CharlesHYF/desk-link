; DeskLink 的 Windows 安装包和卸载程序，由 make-installer.sh 编译
; 创建日期：2026-12-23
; 修改日期：2026-12-24

Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma

!include MUI2.nsh
!include LogicLib.nsh
!include WinVer.nsh
!include x64.nsh
!include FileFunc.nsh

!define PRODUCT "DeskLink"
!define PROGRAM "desklink.exe"
!define HELPER "tailnet-helper.exe"
!define UNINSTALLER "uninstall.exe"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.charleshyf.desklink"
!define OLD_UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\DeskLink"
!define INSTALL_MUTEX "Global\com.charleshyf.desklink.setup"

Name "${PRODUCT}"
OutFile "${OUTPUT}"
InstallDir "$PROGRAMFILES64\${PRODUCT}"
RequestExecutionLevel admin
ShowInstDetails nevershow
ShowUninstDetails nevershow
BrandingText "${PRODUCT} ${VERSION}"
SpaceTexts none
; 中文语言文件默认用宋体，换成系统界面的字体
SetFont /LANG=2052 "Microsoft YaHei UI" 9
SetFont /LANG=1033 "Segoe UI" 9

VIProductVersion "${FILE_VERSION}"
VIAddVersionKey "ProductName" "${PRODUCT}"
VIAddVersionKey "FileDescription" "${PRODUCT}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "AGPL-3.0"

!define MUI_ICON "${SOURCE}\icon.ico"
!define MUI_UNICON "${SOURCE}\icon.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEFINISHPAGE_BITMAP "${SOURCE}\welcome.bmp"

!define MUI_WELCOMEPAGE_TITLE "$(WelcomeTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(WelcomeText)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "$(FinishRun)"
!define MUI_FINISHPAGE_RUN_FUNCTION OpenProgram
!insertmacro MUI_PAGE_FINISH

!define MUI_COMPONENTSPAGE_NODESC
!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

LangString WelcomeTitle ${LANG_SIMPCHINESE} "安装 ${PRODUCT}"
LangString WelcomeTitle ${LANG_ENGLISH} "Install ${PRODUCT}"
LangString WelcomeText ${LANG_SIMPCHINESE} "${PRODUCT} 会装到 $INSTDIR，并装好开机启动的后台服务和防火墙规则，这样电脑停在登录界面时也能远程操作。$\r$\n$\r$\n已经安装过的话，设备列表和设置会保留。"
LangString WelcomeText ${LANG_ENGLISH} "${PRODUCT} will be installed to $INSTDIR, with a background service that starts with Windows and its firewall rules, so that this computer can be controlled at the sign-in screen too.$\r$\n$\r$\nAn existing device list and settings are kept."
LangString FinishRun ${LANG_SIMPCHINESE} "打开 ${PRODUCT}"
LangString FinishRun ${LANG_ENGLISH} "Open ${PRODUCT}"
LangString NeedsWindows ${LANG_SIMPCHINESE} "${PRODUCT} 需要 64 位的 Windows 10 或更新的系统。"
LangString NeedsWindows ${LANG_ENGLISH} "${PRODUCT} needs 64-bit Windows 10 or later."
LangString AlreadyRunning ${LANG_SIMPCHINESE} "${PRODUCT} 的安装程序已经打开了。"
LangString AlreadyRunning ${LANG_ENGLISH} "The ${PRODUCT} installer is already open."
LangString OldVersion ${LANG_SIMPCHINESE} "这台电脑装有旧版 ${PRODUCT}，要先卸载它才能继续。$\r$\n$\r$\n点 $\"确定$\" 打开旧版的卸载程序，卸载完成后会自动继续安装。"
LangString OldVersion ${LANG_ENGLISH} "The previous generation of ${PRODUCT} is installed here and has to be removed first.$\r$\n$\r$\nChoose OK to open its uninstaller. This installation goes on when it is done."
LangString OldVersionLeft ${LANG_SIMPCHINESE} "旧版 ${PRODUCT} 还没有卸载完，点 $\"重试$\" 继续等待。"
LangString OldVersionLeft ${LANG_ENGLISH} "The previous generation of ${PRODUCT} has not been removed yet. Choose Retry to keep waiting."
LangString CloseFailed ${LANG_SIMPCHINESE} "没能关闭正在运行的 ${PRODUCT}，请重启电脑后再安装。"
LangString CloseFailed ${LANG_ENGLISH} "Could not close the running ${PRODUCT}. Restart the computer and try again."
LangString CopyFailed ${LANG_SIMPCHINESE} "没能写入 $INSTDIR，请重启电脑后再安装。"
LangString CopyFailed ${LANG_ENGLISH} "Could not write to $INSTDIR. Restart the computer and try again."
LangString ServiceFailed ${LANG_SIMPCHINESE} "后台服务没有装好，请重新运行安装程序。详细信息："
LangString ServiceFailed ${LANG_ENGLISH} "The background service could not be set up. Run the installer again. Details:"
LangString ProgramPart ${LANG_SIMPCHINESE} "${PRODUCT} 程序和后台服务"
LangString ProgramPart ${LANG_ENGLISH} "${PRODUCT} and its background service"
LangString DataPart ${LANG_SIMPCHINESE} "设备列表、设置和日志"
LangString DataPart ${LANG_ENGLISH} "Device list, settings and logs"

Function .onInit
  ${IfNot} ${AtLeastWin10}
  ${OrIfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "$(NeedsWindows)" /SD IDOK
    SetErrorLevel 2
    Quit
  ${EndIf}

  SetRegView 64
  System::Call 'kernel32::CreateMutex(p 0, i 0, t "${INSTALL_MUTEX}") p .r0 ?e'
  Pop $1
  ${If} $1 = 183
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(AlreadyRunning)" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
FunctionEnd

; 旧版的卸载程序会先把自己复制到临时目录再运行，所以按卸载项是否还在来判断有没有完成。
Function RemoveOldVersion
  ReadRegStr $0 HKLM "${OLD_UNINSTALL_KEY}" "UninstallString"
  ${If} $0 == ""
    Return
  ${EndIf}

  MessageBox MB_OKCANCEL|MB_ICONINFORMATION "$(OldVersion)" /SD IDCANCEL IDOK +3
  SetErrorLevel 4
  Quit

  ExecWait '$0'
  waitAgain:
  StrCpy $1 0
  ${DoWhile} $1 < 120
    ReadRegStr $0 HKLM "${OLD_UNINSTALL_KEY}" "UninstallString"
    ${If} $0 == ""
      Sleep 2000
      Return
    ${EndIf}

    Sleep 1000
    IntOp $1 $1 + 1
  ${Loop}

  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(OldVersionLeft)" /SD IDCANCEL IDRETRY waitAgain
  SetErrorLevel 4
  Quit
FunctionEnd

Section
  SetShellVarContext all
  Call RemoveOldVersion

  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File "${SOURCE}\${PROGRAM}"
  nsExec::ExecToStack '"$PLUGINSDIR\${PROGRAM}" setup close --dir "$INSTDIR"'
  Pop $0
  Pop $1
  ${If} $0 != 0
    DetailPrint "$1"
    MessageBox MB_OK|MB_ICONSTOP "$(CloseFailed)" /SD IDOK
    SetErrorLevel 5
    Quit
  ${EndIf}

  ; 杀毒软件扫描时会短暂占用文件，写不进去就重试，最多约 10 秒
  SetOverwrite try
  SetOutPath "$INSTDIR"
  ${ForEach} $2 1 20 + 1
    StrCpy $3 "failed"
    ClearErrors
    File "${SOURCE}\${PROGRAM}"
    File "${SOURCE}\${HELPER}"
    File "${SOURCE}\LICENSE.txt"
    WriteUninstaller "$INSTDIR\${UNINSTALLER}"
    ${IfNot} ${Errors}
      StrCpy $3 "copied"
      ${ExitFor}
    ${EndIf}

    Sleep 500
  ${Next}

  ${If} $3 != "copied"
    ; 覆盖安装没装成时，让原来的后台服务继续运行
    ReadRegStr $4 HKLM "${UNINSTALL_KEY}" "InstallLocation"
    ${If} $4 != ""
      nsExec::ExecToStack '"$INSTDIR\${PROGRAM}" setup install'
      Pop $4
      Pop $4
    ${EndIf}

    MessageBox MB_OK|MB_ICONSTOP "$(CopyFailed)" /SD IDOK
    SetErrorLevel 6
    Quit
  ${EndIf}

  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${PROGRAM}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "Publisher" "CharlesHYF"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "URLInfoAbout" "https://github.com/CharlesHYF/desk-link"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\${UNINSTALLER}"'
  WriteRegStr HKLM "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\${UNINSTALLER}" /S'
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "EstimatedSize" $0

  CreateShortcut "$SMPROGRAMS\${PRODUCT}.lnk" "$INSTDIR\${PROGRAM}"
  CreateShortcut "$DESKTOP\${PRODUCT}.lnk" "$INSTDIR\${PROGRAM}"

  nsExec::ExecToStack '"$INSTDIR\${PROGRAM}" setup install'
  Pop $0
  Pop $1
  ${If} $0 != 0
    MessageBox MB_OK|MB_ICONSTOP "$(ServiceFailed)$\r$\n$1" /SD IDOK
    SetErrorLevel 7
    Quit
  ${EndIf}
SectionEnd

; 安装程序以管理员身份运行，经资源管理器打开才是当前用户的普通权限。
Function OpenProgram
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${PROGRAM}"'
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

Section "un.$(ProgramPart)" ProgramSection
  SectionIn RO
SectionEnd

Section "un.$(DataPart)" DataSection
SectionEnd

; 数据由程序自己清理，所以要在删除程序之前执行。
Section "-un.Remove"
  SetShellVarContext all
  StrCpy $2 ""
  ${IfNot} ${SectionIsSelected} ${DataSection}
    StrCpy $2 "--keep-data"
  ${EndIf}

  ${GetParameters} $3
  ClearErrors
  ${GetOptions} $3 "/KEEPDATA" $4
  ${IfNot} ${Errors}
    StrCpy $2 "--keep-data"
  ${EndIf}

  nsExec::ExecToStack '"$INSTDIR\${PROGRAM}" setup uninstall $2'
  Pop $0
  Pop $1
  ${If} $0 != 0
    SetErrorLevel 7
  ${EndIf}

  Delete "$SMPROGRAMS\${PRODUCT}.lnk"
  Delete "$DESKTOP\${PRODUCT}.lnk"
  ; 程序刚退出时文件可能还被占用，最多等 5 秒
  ${ForEach} $4 1 20 + 1
    ClearErrors
    Delete "$INSTDIR\${PROGRAM}"
    ${IfNot} ${Errors}
      ${ExitFor}
    ${EndIf}
    Sleep 250
  ${Next}

  ; 还删不掉就先改名再留到重启时删，不影响重启前重新安装
  ${If} ${FileExists} "$INSTDIR\${PROGRAM}"
    Rename "$INSTDIR\${PROGRAM}" "$INSTDIR\${PROGRAM}.old"
    Delete /REBOOTOK "$INSTDIR\${PROGRAM}.old"
  ${EndIf}

  Delete /REBOOTOK "$INSTDIR\${HELPER}"
  Delete /REBOOTOK "$INSTDIR\LICENSE.txt"
  Delete /REBOOTOK "$INSTDIR\${UNINSTALLER}"
  RMDir /r /REBOOTOK "$INSTDIR\update"
  RMDir /REBOOTOK "$INSTDIR"
  DeleteRegKey HKLM "${UNINSTALL_KEY}"
SectionEnd
