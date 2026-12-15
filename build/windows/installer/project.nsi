Unicode true
ManifestDPIAware true

!define PRODUCT_NAME "uniTerm"
!define BINARY "uniTerm.exe"
!ifndef VERSION
  !define VERSION "dev"
!endif
!ifndef VCXSRV_DIR
  !define VCXSRV_DIR "plugins\vcxsrv"
!endif

Name "${PRODUCT_NAME}"
!ifdef ARG_WAILS_AMD64_BINARY
  OutFile "..\..\bin\uniTerm-amd64-installer.exe"
!else
  OutFile "..\..\bin\uniTerm-arm64-installer.exe"
!endif
InstallDir "$PROGRAMFILES64\${PRODUCT_NAME}"
RequestExecutionLevel admin
SetCompressor /SOLID lzma
SetCompressorDictSize 128

!include "MUI2.nsh"
!include "LogicLib.nsh"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${BINARY}"
; Launch uniTerm via Explorer on finish-page "Run" so it never inherits the
; installer's elevated token. Admin is opted in explicitly by the user.
!define MUI_FINISHPAGE_RUN_FUNCTION "LaunchUnelevated"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

Function .onInit
  Call CheckAndCloseProcess
FunctionEnd

; Launch via Explorer (normal privileges) so uniTerm does not inherit the
; installer's elevated token.
Function LaunchUnelevated
  Exec 'explorer.exe "$INSTDIR\${BINARY}"'
FunctionEnd

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

; The wizard pages localize to the OS language, so the custom dialogs below
; must follow suit via LangString instead of hardcoded Chinese.
LangString MSG_FORCE_CLOSE_PROMPT ${LANG_SIMPCHINESE} "${PRODUCT_NAME} 正在运行。安装前需要先关闭它。是否强制关闭进程？"
LangString MSG_FORCE_CLOSE_PROMPT ${LANG_ENGLISH} "${PRODUCT_NAME} is currently running and must be closed before installing. Force-close the process?"
LangString MSG_CLOSE_MANUALLY ${LANG_SIMPCHINESE} "请手动关闭 ${PRODUCT_NAME} 后再继续安装。"
LangString MSG_CLOSE_MANUALLY ${LANG_ENGLISH} "Please close ${PRODUCT_NAME} manually and then continue installing."

Function CheckAndCloseProcess
  check_process:
  ; Use findstr to filter tasklist output: only match if process name appears in output
  nsExec::ExecToStack 'cmd /c tasklist /FI "IMAGENAME eq ${BINARY}" /NH 2>nul | findstr /I "${BINARY}"'
  Pop $0
  Pop $1
  ; findstr returns 0 only if the process name is found in output
  ${If} $0 != "0"
    Return
  ${EndIf}

  ; Process is running — ask user
  MessageBox MB_YESNO|MB_ICONQUESTION "$(MSG_FORCE_CLOSE_PROMPT)" /SD IDYES IDNO no_kill
  nsExec::ExecToStack 'cmd /c taskkill /F /IM "${BINARY}"'
  Pop $0
  Sleep 1500
  Goto check_process

  no_kill:
  MessageBox MB_OK|MB_ICONEXCLAMATION "$(MSG_CLOSE_MANUALLY)"
  Abort
FunctionEnd

; telnet:// console links (EVE-NG devices, GNS3 nodes). These schemes are
; normally already owned by whatever telnet client the user installed
; (PuTTY, SecureCRT, Tera Term, the GNS3 WebClient Pack), so a scheme is only
; claimed when it has no handler yet — silently stealing it would break links
; those users rely on. UniTermHandler marks the schemes this installer did
; claim, so the uninstaller removes only its own.
Function RegisterConsoleSchemes
  ReadRegStr $0 HKCR "telnet\shell\open\command" ""
  StrCmp $0 "" 0 telnet_kept
  WriteRegStr HKCR "telnet" "" "URL:Telnet Protocol"
  WriteRegStr HKCR "telnet" "URL Protocol" ""
  WriteRegStr HKCR "telnet\DefaultIcon" "" '"$INSTDIR\${BINARY}",0'
  WriteRegStr HKCR "telnet\shell\open\command" "" '"$INSTDIR\${BINARY}" "%1"'
  WriteRegStr HKCR "telnet" "UniTermHandler" "1"
  telnet_kept:

  ReadRegStr $0 HKCR "gns3+telnet\shell\open\command" ""
  StrCmp $0 "" 0 gns3_kept
  WriteRegStr HKCR "gns3+telnet" "" "URL:GNS3 Telnet Console"
  WriteRegStr HKCR "gns3+telnet" "URL Protocol" ""
  WriteRegStr HKCR "gns3+telnet\DefaultIcon" "" '"$INSTDIR\${BINARY}",0'
  WriteRegStr HKCR "gns3+telnet\shell\open\command" "" '"$INSTDIR\${BINARY}" "%1"'
  WriteRegStr HKCR "gns3+telnet" "UniTermHandler" "1"
  gns3_kept:
FunctionEnd

Function un.UnregisterConsoleSchemes
  ReadRegStr $0 HKCR "telnet" "UniTermHandler"
  StrCmp $0 "1" 0 telnet_keep
  DeleteRegKey HKCR "telnet"
  telnet_keep:

  ReadRegStr $0 HKCR "gns3+telnet" "UniTermHandler"
  StrCmp $0 "1" 0 gns3_keep
  DeleteRegKey HKCR "gns3+telnet"
  gns3_keep:
FunctionEnd

Section "Install"
  SetOutPath "$INSTDIR"
!ifdef ARG_WAILS_AMD64_BINARY
  File "/oname=${BINARY}" "${ARG_WAILS_AMD64_BINARY}"
!else
  File "/oname=${BINARY}" "${ARG_WAILS_ARM64_BINARY}"
!endif
  SetOutPath "$INSTDIR\plugins\vcxsrv"
  File /r "${VCXSRV_DIR}\*"
  SetOutPath "$INSTDIR"
  CreateShortCut "$DESKTOP\${PRODUCT_NAME}.lnk" "$INSTDIR\${BINARY}"
  CreateDirectory "$SMPROGRAMS\${PRODUCT_NAME}"
  CreateShortCut "$SMPROGRAMS\${PRODUCT_NAME}\${PRODUCT_NAME}.lnk" "$INSTDIR\${BINARY}"
  CreateShortCut "$SMPROGRAMS\${PRODUCT_NAME}\Uninstall.lnk" "$INSTDIR\uninstall.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "DisplayName" "${PRODUCT_NAME}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "DisplayIcon" '"$INSTDIR\${BINARY}"'
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "Publisher" "uniTerm"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "DisplayVersion" "${VERSION}"
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "NoModify" 1
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}" "NoRepair" 1
  ; Register uniterm:// custom URL protocol (issue #1571)
  WriteRegStr HKCR "uniterm" "" "URL:uniTerm Protocol"
  WriteRegStr HKCR "uniterm" "URL Protocol" ""
  WriteRegStr HKCR "uniterm\DefaultIcon" "" '"$INSTDIR\${BINARY}",0'
  WriteRegStr HKCR "uniterm\shell\open\command" "" '"$INSTDIR\${BINARY}" "%1"'
  ; Register telnet:// and gns3+telnet:// console handlers (claim-if-free).
  Call RegisterConsoleSchemes
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\${BINARY}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir /r "$INSTDIR\plugins\vcxsrv"
  RMDir "$INSTDIR\plugins"
  RMDir "$INSTDIR"
  Delete "$DESKTOP\${PRODUCT_NAME}.lnk"
  Delete "$SMPROGRAMS\${PRODUCT_NAME}\${PRODUCT_NAME}.lnk"
  Delete "$SMPROGRAMS\${PRODUCT_NAME}\Uninstall.lnk"
  RMDir "$SMPROGRAMS\${PRODUCT_NAME}"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}"
  DeleteRegKey HKCR "uniterm"
  ; Remove telnet:// / gns3+telnet:// only if this install claimed them.
  Call un.UnregisterConsoleSchemes
SectionEnd
