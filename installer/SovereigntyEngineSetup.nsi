; Sovereignty Engine Suite - Windows setup (NSIS 3)
; Builds SovereigntyEngineSetup.exe from the two program builds in the project root.
;
;   makensis installer\SovereigntyEngineSetup.nsi        (Windows: NSIS 3.x)
;   makensis installer/SovereigntyEngineSetup.nsi        (Linux/macOS: apt/brew install nsis)
;
; What it does
;   * installs to  C:\Program Files\Sovereignty Engine Suite  (x64 or ARM64 build, chosen automatically)
;   * Start menu: Sovereignty Engine Suite, Open data folder, Reset demo data, Installation guide, Uninstall
;   * optional desktop shortcut
;   * registers in Settings > Apps (Add/Remove Programs) with a clean uninstaller
;   * user data is NOT in Program Files: it lives in %LOCALAPPDATA%\SovereigntyEngineSuite
;     (state, logs, backups) and is kept on uninstall unless the user chooses to delete it

Unicode true
SetCompressor /SOLID lzma

!define APPNAME     "Sovereignty Engine Suite"
!define COMPANY     "Panacea Vista Solutions"
!define VERSION     "3.0.0"
!define VERSION4    "3.0.0.0"
!define EXE         "SovereigntyEngine.exe"
!define REGKEY      "Software\Microsoft\Windows\CurrentVersion\Uninstall\SovereigntyEngineSuite"
!define DATADIR     "$LOCALAPPDATA\SovereigntyEngineSuite"

!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

Name "${APPNAME} ${VERSION}"
OutFile "..\SovereigntyEngineSetup.exe"
InstallDir "$PROGRAMFILES64\${APPNAME}"
InstallDirRegKey HKLM "${REGKEY}" "InstallLocation"
RequestExecutionLevel admin
BrandingText "${COMPANY}"
ShowInstDetails show
ShowUninstDetails show

VIProductVersion "${VERSION4}"
VIAddVersionKey "ProductName"     "${APPNAME}"
VIAddVersionKey "CompanyName"     "${COMPANY}"
VIAddVersionKey "FileDescription" "${APPNAME} Setup"
VIAddVersionKey "FileVersion"     "${VERSION}"
VIAddVersionKey "ProductVersion"  "${VERSION}"
VIAddVersionKey "LegalCopyright"  "(c) 2026 ${COMPANY}"

!define MUI_ICON   "app.ico"
!define MUI_UNICON "app.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Install ${APPNAME} ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "This installs the Sovereignty Engine Suite: per-app workspaces, ATAG tagging, cross-cloud transmission flagging, SECURE/INSECURE storage audits, the Degree of Sovereignty score and flag history.$\r$\n$\r$\nThe app runs only on this computer (http://127.0.0.1:8790). Your data is kept in %LOCALAPPDATA%\SovereigntyEngineSuite.$\r$\n$\r$\nClick Next to continue."
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Start Sovereignty Engine Suite now"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchAsUser
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\INSTALL.md"
!define MUI_FINISHPAGE_SHOWREADME_TEXT "Open the installation guide"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "license.txt"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
  ${AndIfNot} ${IsNativeARM64}
    MessageBox MB_ICONSTOP "${APPNAME} needs 64-bit Windows 10 or 11 (x64 or ARM64)."
    Abort
  ${EndIf}
  SetRegView 64
FunctionEnd

; start the app without administrator rights (explorer launches it as the signed-in user)
Function LaunchAsUser
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${EXE}"'
FunctionEnd

Section "!Sovereignty Engine Suite (required)" SecCore
  SectionIn RO
  ; stop a running copy so its files can be replaced; its state is saved every few seconds
  nsExec::Exec 'taskkill /IM ${EXE} /T'
  Sleep 1500
  nsExec::Exec 'taskkill /F /IM ${EXE} /T'

  SetOutPath "$INSTDIR"
  ${If} ${IsNativeARM64}
    File "/oname=${EXE}" "..\SovereigntyEngine-arm64.exe"
  ${Else}
    File "..\SovereigntyEngine.exe"
  ${EndIf}
  File "app.ico"
  File "/oname=README.md" "..\README.md"
  File "/oname=INSTALL.md" "..\docs\INSTALL.md"
  File "/oname=LICENSE.txt" "license.txt"

  ; Start menu (all users)
  SetShellVarContext all
  CreateDirectory "$SMPROGRAMS\${APPNAME}"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\app.ico" 0 SW_SHOWNORMAL "" "Start the Sovereignty Engine and open it in your browser"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\Open data folder.lnk" "$INSTDIR\${EXE}" "-open-data" "$WINDIR\explorer.exe" 0 SW_SHOWMINIMIZED "" "Open %LOCALAPPDATA%\SovereigntyEngineSuite"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\Reset demo data.lnk" "$INSTDIR\${EXE}" "-reset-demo" "$INSTDIR\app.ico" 0 SW_SHOWNORMAL "" "Back up current data and start again with the demo workspace"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\Installation guide.lnk" "$INSTDIR\INSTALL.md"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\Uninstall ${APPNAME}.lnk" "$INSTDIR\Uninstall.exe"
  SetShellVarContext current

  ; uninstaller + Settings > Apps entry
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKLM "${REGKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKLM "${REGKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${REGKEY}" "Publisher" "${COMPANY}"
  WriteRegStr HKLM "${REGKEY}" "DisplayIcon" "$INSTDIR\app.ico"
  WriteRegStr HKLM "${REGKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKLM "${REGKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr HKLM "${REGKEY}" "URLInfoAbout" "http://127.0.0.1:8790/"
  WriteRegDWORD HKLM "${REGKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${REGKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKLM "${REGKEY}" "EstimatedSize" "$0"
SectionEnd

Section "Desktop shortcut" SecDesktop
  SetShellVarContext all
  CreateShortcut "$DESKTOP\${APPNAME}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\app.ico" 0
  SetShellVarContext current
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCore} "The application (engine, web interface and demo data). About 8 MB."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "Add a shortcut to the desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Function un.onInit
  SetRegView 64
FunctionEnd

Section "Uninstall"
  nsExec::Exec 'taskkill /IM ${EXE} /T'
  Sleep 1500
  nsExec::Exec 'taskkill /F /IM ${EXE} /T'

  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\app.ico"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\INSTALL.md"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  SetShellVarContext all
  Delete "$SMPROGRAMS\${APPNAME}\*.lnk"
  RMDir "$SMPROGRAMS\${APPNAME}"
  Delete "$DESKTOP\${APPNAME}.lnk"
  SetShellVarContext current

  DeleteRegKey HKLM "${REGKEY}"

  ; user data is kept unless the user asks to remove it (silent uninstall keeps it)
  IfSilent keep
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Also delete your Sovereignty Engine data (workspaces, flags, audit trail, logs and backups) in$\r$\n${DATADIR} ?$\r$\n$\r$\nChoose No to keep it for a later reinstall." IDNO keep
    RMDir /r "${DATADIR}"
  keep:
SectionEnd
