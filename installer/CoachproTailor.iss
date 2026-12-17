; Inno Setup script for the shop installer (compile on Windows with Inno Setup 6).
; Put the PREPARED CoachproTailor.exe (made with the Key Maker) in ..\dist first.
#define AppName "Coachpro Tailor"
#define AppVersion "1.0.0"

[Setup]
AppId={{6C0E7A52-3B7E-4F55-9D8A-1C2B3A4D5E61}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher=Coachpro
DefaultDirName={autopf}\Coachpro Tailor
DefaultGroupName=Coachpro Tailor
OutputDir=..\dist
OutputBaseFilename=CoachproTailor-Setup-{#AppVersion}
SetupIconFile=..\build\icon.ico
UninstallDisplayIcon={app}\CoachproTailor.exe
Compression=lzma2
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
WizardStyle=modern
; The shop data in C:\ProgramData\CoachproTailor is never removed by uninstall.

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Dirs]
Name: "{commonappdata}\CoachproTailor"; Permissions: users-modify

[Files]
Source: "..\dist\CoachproTailor.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\docs\README-Urdu.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\docs\README-English.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Coachpro Tailor"; Filename: "{app}\CoachproTailor.exe"
Name: "{group}\Read me (Urdu)"; Filename: "{app}\README-Urdu.txt"
Name: "{autodesktop}\Coachpro Tailor"; Filename: "{app}\CoachproTailor.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\CoachproTailor.exe"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall skipifsilent
