; DeskLink 的 Windows 安装包和卸载程序，由 make-installer.sh 编译
; 创建日期：2026-12-23
; 修改日期：2026-12-25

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
!define DEFAULT_DIR "$PROGRAMFILES64\${PRODUCT}"

; 这台电脑上已经装好的位置，没有装过时为空
Var Previous

Name "${PRODUCT}"
OutFile "${OUTPUT}"
InstallDir "${DEFAULT_DIR}"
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
!define MUI_DIRECTORYPAGE_TEXT_TOP "$(FolderText)"
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE LeaveFolderPage
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_NOREBOOTSUPPORT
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
LangString WelcomeText ${LANG_SIMPCHINESE} "除了程序，还会装好开机启动的后台服务和防火墙规则，这样电脑停在登录界面时也能远程操作。$\r$\n$\r$\n已经安装过的话，设备列表和设置会保留。"
LangString WelcomeText ${LANG_ENGLISH} "${PRODUCT} comes with a background service that starts with Windows and its firewall rules, so that this computer can be controlled at the sign-in screen too.$\r$\n$\r$\nAn existing device list and settings are kept."
LangString FolderText ${LANG_SIMPCHINESE} "选择 ${PRODUCT} 的安装位置，程序放在其中的 ${PRODUCT} 文件夹里。已经安装过时换一个位置，程序会移过去。"
LangString FolderText ${LANG_ENGLISH} "Choose where to install ${PRODUCT}. It goes into a ${PRODUCT} folder there. Choosing another place moves an existing installation."
LangString WrongDisk ${LANG_SIMPCHINESE} "${PRODUCT} 只能装在这台电脑的 NTFS 磁盘上，不能是 U 盘或网络磁盘。"
LangString WrongDisk ${LANG_ENGLISH} "${PRODUCT} can only be installed on an NTFS disk of this computer, not on a removable or network drive."
LangString HasOtherFiles ${LANG_SIMPCHINESE} "$INSTDIR 里已经有其他文件，或者它是指向别处的链接，请换一个位置。"
LangString HasOtherFiles ${LANG_ENGLISH} "$INSTDIR already holds other files or is a link. Choose another place."
LangString UnsafeFolder ${LANG_SIMPCHINESE} "不能装在 $INSTDIR，普通用户可以改名或替换它的上级文件夹，而 ${PRODUCT} 的后台服务以系统权限运行。$\r$\n$\r$\n请直接装在磁盘根目录下（例如 $1${PRODUCT}），或者用默认位置。"
LangString UnsafeFolder ${LANG_ENGLISH} "${PRODUCT} cannot go into $INSTDIR: other users can rename or replace a folder above it, and its background service runs with system rights.$\r$\n$\r$\nInstall it right at the root of a disk ($1${PRODUCT} for example) or in the default place."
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

  ; 更新时沿用原来的位置，用 /D= 指定了其他位置的除外
  ReadRegStr $Previous HKLM "${UNINSTALL_KEY}" "InstallLocation"
  ${If} $Previous != ""
  ${AndIf} $INSTDIR == "${DEFAULT_DIR}"
    StrCpy $INSTDIR $Previous
  ${EndIf}
FunctionEnd

; 安装前要用到程序自带的命令，先放一份到安装程序的临时文件夹。
Function UnpackProgram
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File "${SOURCE}\${PROGRAM}"
FunctionEnd

; 安装文件夹不能是链接，里面只允许有上次没删干净的程序文件。不符合时 $0 是原因，否则为空。
Function CheckContents
  StrCpy $0 ""
  ; 链接本身仍归创建它的人所有，之后能改到别处，1024 表示是链接
  System::Call 'kernel32::GetFileAttributesW(w "$INSTDIR") i .r2'
  IntOp $1 $2 & 1024
  ${If} $2 != -1
  ${AndIf} $1 <> 0
    StrCpy $0 "$(HasOtherFiles)"
    Return
  ${EndIf}

  FindFirst $1 $2 "$INSTDIR\*.*"
  ${DoWhile} $2 != ""
    ${If} $2 != "."
    ${AndIf} $2 != ".."
    ${AndIf} $2 != "${PROGRAM}"
    ${AndIf} $2 != "${PROGRAM}.old"
    ${AndIf} $2 != "${HELPER}"
    ${AndIf} $2 != "${HELPER}.old"
    ${AndIf} $2 != "${UNINSTALLER}"
    ${AndIf} $2 != "${UNINSTALLER}.old"
    ${AndIf} $2 != "LICENSE.txt"
    ${AndIf} $2 != "LICENSE.txt.old"
      StrCpy $0 "$(HasOtherFiles)"
    ${EndIf}

    FindNext $1 $2
  ${Loop}
  FindClose $1
FunctionEnd

; 后台服务以系统权限运行，所以只能装在能限制写入权限、没有其他文件的文件夹里。
; 不能安装时 $0 是原因，否则为空。
Function CheckFolder
  StrCpy $0 ""
  ${If} $INSTDIR == "${DEFAULT_DIR}"
    Return
  ${EndIf}

  ${GetFileName} $INSTDIR $1
  ${If} $1 != "${PRODUCT}"
    ; $INSTDIR 末尾的反斜杠会被自动去掉，只有 "D:\" 这样的磁盘根目录保留
    StrCpy $2 $INSTDIR 1 -1
    ${If} $2 == "\"
      StrCpy $INSTDIR "$INSTDIR${PRODUCT}"
    ${Else}
      StrCpy $INSTDIR "$INSTDIR\${PRODUCT}"
    ${EndIf}
  ${EndIf}

  ; 3 是本机磁盘，8 表示磁盘支持权限设置
  StrCpy $1 $INSTDIR 3
  System::Call 'kernel32::GetDriveTypeW(w r1) i .r2'
  System::Call 'kernel32::GetVolumeInformationW(w r1, p 0, i 0, p 0, p 0, *i .r3, p 0, i 0)'
  IntOp $3 $3 & 8
  ${If} $2 != 3
  ${OrIf} $3 = 0
    StrCpy $0 "$(WrongDisk)"
    Return
  ${EndIf}

  ${If} $INSTDIR == $Previous
    Return
  ${EndIf}

  Call CheckContents
  ${If} $0 != ""
    Return
  ${EndIf}

  ; 上级文件夹能被普通用户改名时，整个路径可以被换成别的程序
  Call UnpackProgram
  nsExec::ExecToStack '"$PLUGINSDIR\${PROGRAM}" setup check-dir --dir "$INSTDIR"'
  Pop $2
  Pop $1
  ${If} $2 != 0
    StrCpy $1 $INSTDIR 3
    StrCpy $0 "$(UnsafeFolder)"
  ${EndIf}
FunctionEnd

Function LeaveFolderPage
  Call CheckFolder
  ${If} $0 != ""
    MessageBox MB_OK|MB_ICONEXCLAMATION "$0"
    Abort
  ${EndIf}
FunctionEnd

; 其他位置的文件夹默认谁都能改，第一次装进去时改成只有管理员和系统能写。失败时 $0 不是 0。
Function ProtectFolder
  StrCpy $0 0
  ${If} $INSTDIR == "${DEFAULT_DIR}"
  ${OrIf} $INSTDIR == $Previous
    Return
  ${EndIf}

  CreateDirectory "$INSTDIR"
  StrCpy $1 '"$SYSDIR\icacls.exe" "$INSTDIR"'
  nsExec::ExecToStack '$1 /setowner *S-1-5-32-544 /T /Q'
  Pop $0
  Pop $2
  ${If} $0 == 0
    nsExec::ExecToStack '$1 /reset /T /Q'
    Pop $0
    Pop $2
  ${EndIf}

  ${If} $0 == 0
    StrCpy $2 "*S-1-5-18:(OI)(CI)F *S-1-5-32-544:(OI)(CI)F *S-1-5-32-545:(OI)(CI)RX"
    nsExec::ExecToStack '$1 /inheritance:r /grant:r $2 /Q'
    Pop $0
    Pop $2
  ${EndIf}

  ; 从检查到设好权限之间，别人可能抢先建好上级文件夹、放进文件或换成链接，所以再查一遍
  ${If} $0 == 0
    Call CheckContents
    ${If} $0 == ""
      nsExec::ExecToStack '"$PLUGINSDIR\${PROGRAM}" setup check-dir --protected --dir "$INSTDIR"'
      Pop $0
      Pop $2
    ${EndIf}
  ${EndIf}
FunctionEnd

; 还删不掉的文件先改名再留到重启时删，不影响重启前重新安装。
!macro RemoveLater FILE
  ${If} ${FileExists} "${FILE}"
    Rename "${FILE}" "${FILE}.old"
    Delete /REBOOTOK "${FILE}.old"
  ${EndIf}
!macroend

; 删除一个位置上的程序，不动其他文件。
!macro RemovePrograms DIR
  ; 程序刚退出时文件可能还被占用，最多等 5 秒
  ${ForEach} $4 1 20 + 1
    ClearErrors
    Delete "${DIR}\${PROGRAM}"
    Delete "${DIR}\${HELPER}"
    Delete "${DIR}\${UNINSTALLER}"
    Delete "${DIR}\LICENSE.txt"
    ${IfNot} ${Errors}
      ${ExitFor}
    ${EndIf}
    Sleep 250
  ${Next}

  !insertmacro RemoveLater "${DIR}\${PROGRAM}"
  !insertmacro RemoveLater "${DIR}\${HELPER}"
  !insertmacro RemoveLater "${DIR}\${UNINSTALLER}"
  !insertmacro RemoveLater "${DIR}\LICENSE.txt"
  RMDir /r /REBOOTOK "${DIR}\update"
  RMDir /REBOOTOK "${DIR}"
!macroend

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
  Call CheckFolder
  ${If} $0 != ""
    MessageBox MB_OK|MB_ICONSTOP "$0" /SD IDOK
    SetErrorLevel 8
    Quit
  ${EndIf}

  Call UnpackProgram
  nsExec::ExecToStack '"$PLUGINSDIR\${PROGRAM}" setup close --dir "$INSTDIR"'
  Pop $0
  Pop $1
  ${If} $0 == 0
  ${AndIf} $Previous != ""
  ${AndIf} $Previous != $INSTDIR
    nsExec::ExecToStack '"$PLUGINSDIR\${PROGRAM}" setup close --dir "$Previous"'
    Pop $0
    Pop $1
  ${EndIf}

  ${If} $0 != 0
    DetailPrint "$1"
    MessageBox MB_OK|MB_ICONSTOP "$(CloseFailed)" /SD IDOK
    SetErrorLevel 5
    Quit
  ${EndIf}

  ; 杀毒软件扫描时会短暂占用文件，写不进去就重试，最多约 10 秒
  SetOverwrite try
  Call ProtectFolder
  SetOutPath "$INSTDIR"
  StrCpy $3 "failed"
  ${ForEach} $2 1 20 + 1
    ${If} $0 != 0
      ${ExitFor}
    ${EndIf}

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
    ${If} $Previous != ""
      nsExec::ExecToStack '"$Previous\${PROGRAM}" setup install'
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

  ; 换了位置，新位置能用之后再删掉原来的程序
  ${If} $Previous != ""
  ${AndIf} $Previous != $INSTDIR
    !insertmacro RemovePrograms "$Previous"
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
  !insertmacro RemovePrograms "$INSTDIR"
  DeleteRegKey HKLM "${UNINSTALL_KEY}"
SectionEnd
