; Sovereignty Engine Suite - Windows setup (Inno Setup 6.3+)
; Alternative to SovereigntyEngineSetup.nsi; produces the same kind of installer.
;
;   "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" installer\SovereigntyEngineSetup.iss
;
; Output: SovereigntyEngineSetup-inno.exe in the project root.

#define AppName    "Sovereignty Engine Suite"
#define AppVersion "3.0.0"
#define Company    "Panacea Vista Solutions"
#define AppExe     "SovereigntyEngine.exe"

[Setup]
AppId={{6B4E2C1D-5A7F-4C3B-9E21-3A7F0C5D0300}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#Company}
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
OutputDir=..
OutputBaseFilename=SovereigntyEngineSetup-inno
SetupIconFile=app.ico
UninstallDisplayIcon={app}\app.ico
LicenseFile=license.txt
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible or arm64
ArchitecturesInstallIn64BitMode=x64compatible or arm64
MinVersion=10.0
CloseApplications=force
VersionInfoVersion={#AppVersion}.0
VersionInfoCompany={#Company}
VersionInfoDescription={#AppName} Setup

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Shortcuts:"; Flags: unchecked

[Files]
Source: "..\SovereigntyEngine.exe";       DestDir: "{app}"; DestName: "{#AppExe}"; Check: not IsArm64; Flags: ignoreversion
Source: "..\SovereigntyEngine-arm64.exe"; DestDir: "{app}"; DestName: "{#AppExe}"; Check: IsArm64;     Flags: ignoreversion
Source: "app.ico";                       DestDir: "{app}"
Source: "..\README.md";                  DestDir: "{app}"
Source: "..\docs\INSTALL.md";            DestDir: "{app}"
Source: "license.txt";                   DestDir: "{app}"; DestName: "LICENSE.txt"

[Icons]
Name: "{group}\{#AppName}";               Filename: "{app}\{#AppExe}"; IconFilename: "{app}\app.ico"; Comment: "Start the Sovereignty Engine and open it in your browser"
Name: "{group}\Open data folder";         Filename: "{app}\{#AppExe}"; Parameters: "-open-data"; Comment: "Open %LOCALAPPDATA%\SovereigntyEngineSuite"
Name: "{group}\Reset demo data";          Filename: "{app}\{#AppExe}"; Parameters: "-reset-demo"; IconFilename: "{app}\app.ico"
Name: "{group}\Installation guide";       Filename: "{app}\INSTALL.md"
Name: "{group}\Uninstall {#AppName}";     Filename: "{uninstallexe}"
Name: "{autodesktop}\{#AppName}";         Filename: "{app}\{#AppExe}"; IconFilename: "{app}\app.ico"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Description: "Start {#AppName} now"; Flags: postinstall nowait skipifsilent runasoriginaluser

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM {#AppExe} /T"; Flags: runhidden; RunOnceId: "StopEngine"

[Code]
// Ask whether to delete the user's data folder (kept by default).
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  DataDir: String;
begin
  if CurUninstallStep = usPostUninstall then
  begin
    DataDir := ExpandConstant('{localappdata}\SovereigntyEngineSuite');
    if DirExists(DataDir) and not UninstallSilent then
      if MsgBox('Also delete your Sovereignty Engine data (workspaces, flags, audit trail, logs and backups) in' + #13#10 + DataDir + ' ?' + #13#10#13#10 +
                'Choose No to keep it for a later reinstall.', mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
        DelTree(DataDir, True, True, True);
  end;
end;
