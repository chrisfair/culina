!include "MUI2.nsh"

!ifndef VERSION
  !define VERSION "0.3.1"
!endif
!ifndef ARCH
  !define ARCH "amd64"
!endif
!ifndef BINARY
  !define BINARY "culina.exe"
!endif
!ifndef OUTFILE
  !define OUTFILE "Culina-windows-setup.exe"
!endif

Name "Culina"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Culina"
InstallDirRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "InstallLocation"
RequestExecutionLevel user
Unicode true
SetCompressor /SOLID lzma

!define MUI_ICON "..\..\assets\culina.ico"
!define MUI_UNICON "..\..\assets\culina.ico"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\culina.exe"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Section "Culina"
  SetOutPath "$INSTDIR"
  File "/oname=culina.exe" "${BINARY}"
  File "..\..\assets\culina.ico"

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\Culina"
  CreateShortcut "$SMPROGRAMS\Culina\Culina.lnk" "$INSTDIR\culina.exe" "" "$INSTDIR\culina.ico"
  CreateShortcut "$SMPROGRAMS\Culina\Uninstall Culina.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortcut "$DESKTOP\Culina.lnk" "$INSTDIR\culina.exe" "" "$INSTDIR\culina.ico"

  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "DisplayName" "Culina (${ARCH})"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "Publisher" "Christopher Patrick Fair"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "DisplayIcon" "$INSTDIR\culina.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$DESKTOP\Culina.lnk"
  Delete "$SMPROGRAMS\Culina\Culina.lnk"
  Delete "$SMPROGRAMS\Culina\Uninstall Culina.lnk"
  RMDir "$SMPROGRAMS\Culina"

  Delete "$INSTDIR\culina.exe"
  Delete "$INSTDIR\culina.ico"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Culina"
SectionEnd
