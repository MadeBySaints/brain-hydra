; The supported build (bin/package-go-windows.ps1) passes /DAppVersion from
; internal/version/version.go. Refuse a bare ISCC run rather than embed a second
; hand-maintained copy of the release string.
#ifndef AppVersion
  #error AppVersion is not defined; build the installer with bin/package-go-windows.ps1
#endif

[Setup]
AppId={{256C589A-05FB-4638-A1BC-445F8B989E69}
AppName=BrainHydra
AppVersion={#AppVersion}
AppPublisher=MadeBySaints
DefaultDirName={localappdata}\Programs\BrainHydra
DefaultGroupName=BrainHydra
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayIcon={app}\brainhydra-desktop.exe
SetupIconFile=brainhydra.ico
OutputDir=..\build\installer
OutputBaseFilename=BrainHydra-Setup-{#AppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
SetupLogging=yes

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; Flags: checkedonce

[Files]
Source: "..\build\release\brainhydra.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\build\release\brainhydra-desktop.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\BrainHydra"; Filename: "{app}\brainhydra-desktop.exe"; WorkingDir: "{app}"; AppUserModelID: "MadeBySaints.BrainHydra"
Name: "{userdesktop}\BrainHydra"; Filename: "{app}\brainhydra-desktop.exe"; WorkingDir: "{app}"; AppUserModelID: "MadeBySaints.BrainHydra"; Tasks: desktopicon

[Run]
Filename: "{app}\brainhydra-desktop.exe"; Description: "Open BrainHydra and connect a project"; Flags: nowait postinstall skipifsilent
