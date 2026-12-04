Unicode True
Target amd64-unicode
RequestExecutionLevel admin
SetCompressor /SOLID zlib
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "nsDialogs.nsh"
!ifndef PAYLOAD
!define PAYLOAD "..\artifacts\installed"
!endif
!ifndef OUTPUT
!define OUTPUT "..\artifacts\JetFXP-Server-1.0.0-setup.exe"
!endif
Name "JetFXP-Server 1.0.0"
OutFile "${OUTPUT}"
InstallDir "$PROGRAMFILES64\JetFXP-Server"
InstallDirRegKey HKLM "Software\JetFXP-Server" "InstallDir"
VIProductVersion "1.0.0.0"
VIAddVersionKey /LANG=1033 "ProductName" "JetFXP-Server"
VIAddVersionKey /LANG=1033 "CompanyName" "www.perplex.click"
VIAddVersionKey /LANG=1033 "LegalCopyright" "© by www.perplex.click"
VIAddVersionKey /LANG=1033 "FileDescription" "JetFXP-Server setup"
VIAddVersionKey /LANG=1033 "FileVersion" "1.0.0"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "../LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
UninstPage custom un.DataPage un.DataLeave
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
Var InstallService
Var AutoStart
Var Firewall
Var PublicProfile
Var DeleteData
Var DataCheckbox
Function .onInit
 SetRegView 64
 StrCpy $InstallService 0
 StrCpy $AutoStart 0
 StrCpy $Firewall 0
 StrCpy $PublicProfile 0
FunctionEnd
Section "JetFXP-Server files (required)" SEC_CORE
 SectionIn RO
 InitPluginsDir
 SetOutPath "$PLUGINSDIR\payload"
 File /r "${PAYLOAD}/*"
 SetOutPath "$PLUGINSDIR"
 File "install.ps1"
SectionEnd
Section "Windows service (manual startup)" SEC_SERVICE
 StrCpy $InstallService 1
SectionEnd
Section /o "Start service automatically with Windows" SEC_AUTO
 StrCpy $InstallService 1
 StrCpy $AutoStart 1
SectionEnd
Section /o "Firewall: Private networks (configured ports; new setup: SFTP 22)" SEC_FIREWALL
 StrCpy $Firewall 1
SectionEnd
Section /o "Firewall: also allow Public networks" SEC_PUBLIC
 MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "Allow the configured server ports on Public networks too? This can expose the server on untrusted networks." IDYES public_allowed IDNO public_declined
 public_allowed:
 StrCpy $Firewall 1
 StrCpy $PublicProfile 1
 public_declined:
SectionEnd
Section -Install
 nsExec::ExecToLog '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\install.ps1" -InstallDir "$INSTDIR" -Payload "$PLUGINSDIR\payload" -Service $InstallService -AutoStart $AutoStart -Firewall $Firewall -PublicProfile $PublicProfile'
 Pop $0
 ${If} $0 != 0
  MessageBox MB_OK|MB_ICONSTOP "Installation failed. Existing files were restored where available. Review the installation log."
  Abort
 ${EndIf}
 SetOutPath "$INSTDIR"
 File "uninstall.ps1"
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 WriteRegStr HKLM "Software\JetFXP-Server" "InstallDir" "$INSTDIR"
 WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\JetFXP-Server" "DisplayName" "JetFXP-Server"
 WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\JetFXP-Server" "DisplayVersion" "1.0.0"
 WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\JetFXP-Server" "Publisher" "Michael Lappenbusch · www.perplex.click"
 WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\JetFXP-Server" "UninstallString" '"$INSTDIR\Uninstall.exe"'
 WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\JetFXP-Server" "URLInfoAbout" "https://www.perplex.click"
 SetShellVarContext all
 CreateDirectory "$SMPROGRAMS\JetFXP-Server"
 CreateShortcut "$SMPROGRAMS\JetFXP-Server\JetFXP-Server.lnk" "$INSTDIR\JetFXP-Server.exe"
SectionEnd
Function un.onInit
 StrCpy $DeleteData 0
 SetRegView 64
FunctionEnd
Function un.DataPage
 StrCpy $DeleteData 0
 nsDialogs::Create 1018
 Pop $0
 ${NSD_CreateLabel} 0 0 100% 40u "Shared files are always retained. Application configuration, protected keys and logs are retained unless you explicitly select deletion below."
 Pop $0
 ${NSD_CreateCheckbox} 0 50u 100% 30u "Delete JetFXP-Server application data from ProgramData (cannot be undone)"
 Pop $DataCheckbox
 nsDialogs::Show
FunctionEnd
Function un.DataLeave
 ${NSD_GetState} $DataCheckbox $DeleteData
 ${If} $DeleteData == ${BST_CHECKED}
  MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "Permanently delete JetFXP-Server settings, accounts, keys, backups and logs? Shared directories will be retained." IDYES data_confirmed
  Abort
  data_confirmed:
 ${EndIf}
FunctionEnd
Section "Uninstall"
 SetRegView 64
 nsExec::ExecToLog '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\uninstall.ps1" -InstallDir "$INSTDIR" -DeleteData $DeleteData'
 Pop $0
 ${If} $0 != 0
  MessageBox MB_OK|MB_ICONSTOP "The service could not be removed. Uninstall was stopped."
  Abort
 ${EndIf}
 !include "uninstall-files.nsh"
 Delete "$INSTDIR\JetFXP-Server.service"
 Delete "$INSTDIR\installation.json"
 Delete "$INSTDIR\package-manifest.json"
 Delete "$INSTDIR\uninstall.ps1"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
 SetShellVarContext all
 Delete "$SMPROGRAMS\JetFXP-Server\JetFXP-Server.lnk"
 RMDir "$SMPROGRAMS\JetFXP-Server"
 DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\JetFXP-Server"
 DeleteRegKey HKLM "Software\JetFXP-Server"
SectionEnd
