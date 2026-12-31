; The installer for Windows; see build.sh. It installs for everyone on the
; computer, because only then may it let phones through the firewall.
Unicode true
SetCompressor /SOLID lzma
!include MUI2.nsh
!include WinVer.nsh
!include x64.nsh

!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\GoShare"

Name "GoShare"
OutFile "${OUT}"
InstallDir "$PROGRAMFILES64\GoShare"
InstallDirRegKey HKLM "${UNINSTALL}" "InstallLocation"
RequestExecutionLevel admin
ManifestDPIAware true
BrandingText "GoShare ${VERSION}"
VIProductVersion "${NUMBERS}.0"
VIAddVersionKey ProductName "GoShare"
VIAddVersionKey FileDescription "GoShare Setup"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey ProductVersion "${VERSION}"
VIAddVersionKey LegalCopyright "GPL-3.0"

!define MUI_ICON "${FROM}\goshare.ico"
!define MUI_UNICON "${FROM}\goshare.ico"
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Open GoShare"
!define MUI_FINISHPAGE_RUN_FUNCTION Open
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastBuild} 19041
    MessageBox MB_ICONSTOP "GoShare needs 64-bit Windows 10, version 2004, or later."
    Abort
  ${EndIf}
  SetRegView 64
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

; The installer runs as administrator. GoShare must not, or files could not be
; dropped on it, so Explorer starts it.
Function Open
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\goshare.exe"'
FunctionEnd

!macro Firewall program
  nsExec::Exec 'netsh advfirewall firewall add rule name="GoShare" dir=in action=allow profile=any program="$INSTDIR\${program}"'
  Pop $0
!macroend

Section
  nsExec::Exec 'taskkill /F /IM goshare.exe'
  Pop $0
  Sleep 500
  SetOutPath $INSTDIR
  File "${FROM}\goshare.exe"
  File "${FROM}\goshare-cli.exe"
  File "${FROM}\goshare.png"
  File "${FROM}\LICENSE.txt"
  File "${FROM}\THIRD-PARTY.txt"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  nsExec::Exec 'netsh advfirewall firewall delete rule name="GoShare"'
  Pop $0
  !insertmacro Firewall goshare.exe
  !insertmacro Firewall goshare-cli.exe

  SetShellVarContext all
  CreateShortcut "$SMPROGRAMS\GoShare.lnk" "$INSTDIR\goshare.exe"
  SetShellVarContext current
  CreateShortcut "$SENDTO\GoShare.lnk" "$INSTDIR\goshare.exe"

  WriteRegStr HKLM "${UNINSTALL}" "DisplayName" "GoShare"
  WriteRegStr HKLM "${UNINSTALL}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTALL}" "DisplayIcon" "$INSTDIR\goshare.exe"
  WriteRegStr HKLM "${UNINSTALL}" "Publisher" "Azvya Erstevan"
  WriteRegStr HKLM "${UNINSTALL}" "URLInfoAbout" "https://goshare.azvya.dev"
  WriteRegStr HKLM "${UNINSTALL}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTALL}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTALL}" "NoRepair" 1
  SectionGetSize 0 $0
  WriteRegDWORD HKLM "${UNINSTALL}" "EstimatedSize" $0
SectionEnd

; Settings and received files stay.
Section Uninstall
  nsExec::Exec 'taskkill /F /IM goshare.exe'
  Pop $0
  Sleep 500
  nsExec::Exec 'netsh advfirewall firewall delete rule name="GoShare"'
  Pop $0
  Delete "$INSTDIR\goshare.exe"
  Delete "$INSTDIR\goshare-cli.exe"
  Delete "$INSTDIR\goshare.png"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\THIRD-PARTY.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  SetShellVarContext all
  Delete "$SMPROGRAMS\GoShare.lnk"
  SetShellVarContext current
  Delete "$SENDTO\GoShare.lnk"
  RMDir /r "$LOCALAPPDATA\GoShare\WebView2"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "GoShare"
  DeleteRegKey HKCU "Software\Classes\goshare"
  DeleteRegKey HKCU "Software\Classes\AppUserModelId\dev.azvya.GoShare"
  DeleteRegKey HKLM "${UNINSTALL}"
SectionEnd
