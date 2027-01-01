; Goswarm Windows installer (Inno Setup 6)
; Invoked by scripts/build-windows-installer.py with preprocessor defines:
;   MyAppName, MyAppId, MyAppVersion, MyNumericVersion, MyArch,
;   MySourceDir, MyOutputDir, MyOutputBaseFilename, MySetupIcon

#ifndef MyAppName
  #define MyAppName "Goswarm"
#endif
#ifndef MyAppId
  #define MyAppId "ai.goswarm.app"
#endif
#ifndef MyAppVersion
  #define MyAppVersion "1.0.0"
#endif
#ifndef MyNumericVersion
  #define MyNumericVersion "1.0.0.0"
#endif
#ifndef MyArch
  #define MyArch "x64"
#endif
#ifndef MySourceDir
  #error "MySourceDir must be defined"
#endif
#ifndef MyOutputDir
  #error "MyOutputDir must be defined"
#endif
#ifndef MyOutputBaseFilename
  #define MyOutputBaseFilename "goswarm-setup"
#endif
#ifndef MySetupIcon
  #error "MySetupIcon must be defined"
#endif

[Setup]
AppId={#MyAppId}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher=Goswarm
AppPublisherURL=https://goswarm.ai
AppSupportURL=https://github.com/monkeyWie/goswarm
AppUpdatesURL=https://github.com/monkeyWie/goswarm/releases
VersionInfoVersion={#MyNumericVersion}
VersionInfoTextVersion={#MyAppVersion}
VersionInfoProductName={#MyAppName}
VersionInfoProductVersion={#MyNumericVersion}
VersionInfoProductTextVersion={#MyAppVersion}
VersionInfoDescription={#MyAppName} Setup ({#MyArch})
DefaultDirName={localappdata}\Programs\{#MyAppName}
UsePreviousAppDir=yes
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir={#MyOutputDir}
OutputBaseFilename={#MyOutputBaseFilename}
SetupIconFile={#MySetupIcon}
UninstallDisplayIcon={app}\{#MyAppName}.exe
UninstallDisplayName={#MyAppName}
Compression=lzma2/ultra64
SolidCompression=yes
LZMANumBlockThreads=2
WizardStyle=modern
CloseApplications=yes
CloseApplicationsFilter=*.exe,*.dll
RestartApplications=no
ShowLanguageDialog=auto
#if MyArch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#elif VER >= 0x06030000
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#else
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
#endif

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "chinesesimplified"; MessagesFile: "compiler:Default.isl,ChineseSimplified.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#MySourceDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\{#MyAppName}"; Filename: "{app}\{#MyAppName}.exe"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppName}.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppName}.exe"; Description: "{cm:LaunchProgram,{#StringChange(MyAppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent
Filename: "{app}\{#MyAppName}.exe"; Flags: nowait skipifnotsilent; Check: RelaunchAfterUpdate

[UninstallRun]
Filename: "{app}\{#MyAppName}.exe"; Parameters: "agent uninstall-skill"; RunOnceId: "GoswarmUninstallSkill"; Flags: runhidden waituntilterminated skipifdoesntexist

[Code]
function OpenProcess(Access: Cardinal; InheritHandle: Boolean; PID: Cardinal): THandle;
  external 'OpenProcess@kernel32.dll stdcall';
function WaitForSingleObject(Handle: THandle; Timeout: Cardinal): Cardinal;
  external 'WaitForSingleObject@kernel32.dll stdcall';
function CloseHandle(Handle: THandle): Boolean;
  external 'CloseHandle@kernel32.dll stdcall';

function InitializeSetup(): Boolean;
var
  Previous: String;
  PID: Integer;
  ProcessHandle: THandle;
begin
  Result := True;
  Previous := GetEnv('NSGO_RESTART_AFTER');
  if (Previous = '') or not WizardSilent then
    Exit;
  { NSGo starts Setup just before exiting. Wait for the executable and DLL
    to be released without terminating any process if the wait times out. }
  Result := False;
  PID := StrToIntDef(Previous, 0);
  if PID <= 0 then
    Exit;
  ProcessHandle := OpenProcess($00100000, False, PID); { SYNCHRONIZE }
  if ProcessHandle = 0 then
  begin
    Result := DLLGetLastError = 87; { ERROR_INVALID_PARAMETER if already gone }
    Exit;
  end;
  try
    Result := WaitForSingleObject(ProcessHandle, 10000) = 0;
  finally
    CloseHandle(ProcessHandle);
  end;
end;

function RelaunchAfterUpdate(): Boolean;
begin
  Result := ExpandConstant('{param:STARTAPP|0}') = '1';
end;
