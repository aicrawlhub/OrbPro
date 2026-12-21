; StockPro Windows installer (NSIS 3, Modern UI 2).
;
; Built by CI for both 64-bit and 32-bit Windows:
;   makensis -DVERSION=0.1.0 -DARCH=amd64 -DBINARY=..\..\bin\StockPro-amd64.exe stockpro.nsi
;   makensis -DVERSION=0.1.0 -DARCH=386   -DBINARY=..\..\bin\StockPro-386.exe   stockpro.nsi
; WEBVIEW2_BOOTSTRAPPER must point at MicrosoftEdgeWebview2Setup.exe (CI downloads it).
;
; Spec (CLAUDE.md 4.2): dark #050810 wizard with the bull artwork, a System
; Dependencies Check page, a first-launch notice gated by a mandatory checkbox,
; and a single dark uninstall confirmation with an optional "delete my data"
; checkbox, with no extra Windows Yes/No or OK boxes.

Unicode true
ManifestDPIAware true
!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"
!include "WinVer.nsh"
!include "x64.nsh"
!include "FileFunc.nsh"

!ifndef VERSION
  !define VERSION "0.1.0"
!endif
!ifndef ARCH
  !define ARCH "amd64"
!endif
!ifndef BINARY
  !error "Pass -DBINARY=path\to\StockPro.exe"
!endif
!ifndef WEBVIEW2_BOOTSTRAPPER
  !define WEBVIEW2_BOOTSTRAPPER "MicrosoftEdgeWebview2Setup.exe"
!endif

!define PRODUCT     "StockPro"
!define PUBLISHER   "Artificial-Unintellegence"
!define EXE         "StockPro.exe"
!define UNINST_KEY  "Software\Microsoft\Windows\CurrentVersion\Uninstall\StockPro"
!define BG          "050810"
!define FG          "E2E8F0"
!define MUSTARD     "FACC15"
!define WV2_GUID    "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${PRODUCT}"
OutFile "..\..\bin\StockPro-${VERSION}-windows-${ARCH}-setup.exe"
!if "${ARCH}" == "386"
  InstallDir "$PROGRAMFILES32\${PRODUCT}"
!else
  InstallDir "$PROGRAMFILES64\${PRODUCT}"
!endif
RequestExecutionLevel admin
BrandingText "STOCK PRO By ${PUBLISHER}"
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName"     "${PRODUCT}"
VIAddVersionKey "CompanyName"     "${PUBLISHER}"
VIAddVersionKey "FileDescription" "${PRODUCT} Installer"
VIAddVersionKey "FileVersion"     "${VERSION}"
VIAddVersionKey "ProductVersion"  "${VERSION}"
VIAddVersionKey "LegalCopyright"  "Copyright (c) ${PUBLISHER}"

; ---- Dark Modern UI -----------------------------------------------------
!define MUI_ICON   "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_BGCOLOR "${BG}"
!define MUI_TEXTCOLOR "${FG}"
!define MUI_INSTFILESPAGE_COLORS "${FG} ${BG}"
!define MUI_INSTFILESPAGE_PROGRESSBAR "colored"
!define MUI_WELCOMEFINISHPAGE_BITMAP   "resources\leftimage.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP_NOSTRETCH
!define MUI_CUSTOMFUNCTION_GUIINIT   DarkInit
!define MUI_CUSTOMFUNCTION_UNGUIINIT un.DarkInit

Var Dialog
Var Agree
Var NextBtn
Var DeleteData
Var DeleteDataBox
Var BoldFont
Var Webview2

; Installer pages
Page custom FirstLaunchPage FirstLaunchLeave
Page custom DependenciesPage
!define MUI_PAGE_CUSTOMFUNCTION_SHOW DarkPage
!insertmacro MUI_PAGE_DIRECTORY
!define MUI_PAGE_CUSTOMFUNCTION_SHOW DarkPage
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Launch StockPro now (first launch takes 1 - 2 minutes)"
!define MUI_PAGE_CUSTOMFUNCTION_SHOW DarkFinish
!insertmacro MUI_PAGE_FINISH

; Uninstaller pages: one dark confirmation, dark progress, dark completion.
UninstPage custom un.ConfirmPage un.ConfirmLeave
!define MUI_PAGE_CUSTOMFUNCTION_SHOW un.DarkPage
!insertmacro MUI_UNPAGE_INSTFILES
!define MUI_PAGE_CUSTOMFUNCTION_SHOW un.DarkFinish
!insertmacro MUI_UNPAGE_FINISH

!insertmacro MUI_LANGUAGE "English"

; ---- Dark helpers ---------------------------------------------------------
!macro DarkWindow
  SetCtlColors $HWNDPARENT ${FG} ${BG}
  GetDlgItem $0 $HWNDPARENT 1034  ; header background
  SetCtlColors $0 ${FG} ${BG}
  GetDlgItem $0 $HWNDPARENT 1037  ; header title
  SetCtlColors $0 ${FG} ${BG}
  GetDlgItem $0 $HWNDPARENT 1038  ; header subtitle
  SetCtlColors $0 ${FG} ${BG}
  GetDlgItem $0 $HWNDPARENT 1256  ; branding text
  SetCtlColors $0 "64748B" ${BG}
!macroend

!macro DarkInner
  FindWindow $0 "#32770" "" $HWNDPARENT
  SetCtlColors $0 ${FG} ${BG}
  ; Colour every static, checkbox and edit on the inner page.
  StrCpy $1 0
  ${Do}
    FindWindow $2 "" "" $0 $1
    ${IfThen} $2 == 0 ${|} ${ExitDo} ${|}
    SetCtlColors $2 ${FG} ${BG}
    StrCpy $1 $2
  ${Loop}
!macroend

Function DarkInit
  !insertmacro DarkWindow
  ${IfNot} ${AtLeastWin10}
    ; Only message box in the installer: StockPro's webview needs Windows 10 or later.
    MessageBox MB_OK|MB_ICONSTOP "StockPro needs Windows 10 or Windows 11."
    Quit
  ${EndIf}
FunctionEnd
Function un.DarkInit
  !insertmacro DarkWindow
FunctionEnd
Function DarkPage
  !insertmacro DarkInner
FunctionEnd
Function un.DarkPage
  !insertmacro DarkInner
FunctionEnd
Function DarkFinish
  !insertmacro DarkInner
  SetCtlColors $mui.FinishPage.Title ${FG} ${BG}
  SetCtlColors $mui.FinishPage.Text ${FG} ${BG}
  SetCtlColors $mui.FinishPage.Run ${FG} ${BG}
FunctionEnd
Function un.DarkFinish
  !insertmacro DarkInner
  SetCtlColors $mui.FinishPage.Title ${FG} ${BG}
  SetCtlColors $mui.FinishPage.Text ${FG} ${BG}
FunctionEnd

; ---- Welcome: first-launch notice, Next disabled until the box is ticked ---
Function FirstLaunchPage
  !insertmacro MUI_HEADER_TEXT "Welcome to StockPro" "NSE intraday ORB scanner by ${PUBLISHER}"
  nsDialogs::Create 1018
  Pop $Dialog
  SetCtlColors $Dialog ${FG} ${BG}
  CreateFont $BoldFont "Segoe UI" 11 700

  ${NSD_CreateBitmap} 0 0 96u 96u ""
  Pop $0
  ${NSD_SetImage} $0 "$PLUGINSDIR\bull96.bmp" $1

  ${NSD_CreateLabel} 70u 4u 230u 26u "! IMPORTANT: FIRST LAUNCH TAKES 1 - 2 MINUTES"
  Pop $0
  SendMessage $0 ${WM_SETFONT} $BoldFont 1
  SetCtlColors $0 ${MUSTARD} ${BG}

  ${NSD_CreateLabel} 70u 34u 230u 60u "The first time you open StockPro, Windows Security scans the new app before it starts. This can take 1 to 2 minutes and the window may not appear straight away. Please wait and do not open it again. After that, StockPro opens in a few seconds."
  Pop $0
  SetCtlColors $0 ${FG} ${BG}

  ${NSD_CreateCheckbox} 70u 104u 230u 14u "I understand first launch takes 1 - 2 minutes"
  Pop $Agree
  SetCtlColors $Agree ${FG} ${BG}
  ${NSD_OnClick} $Agree FirstLaunchToggle

  ${NSD_CreateLabel} 0u 128u 300u 40u "StockPro is analytical software only. ${PUBLISHER} is not a SEBI-registered Investment Adviser or Research Analyst. Intraday trading carries a high risk of loss."
  Pop $0
  SetCtlColors $0 "94A3B8" ${BG}

  GetDlgItem $NextBtn $HWNDPARENT 1
  EnableWindow $NextBtn 0
  nsDialogs::Show
  ${NSD_FreeImage} $1
FunctionEnd

Function FirstLaunchToggle
  ${NSD_GetState} $Agree $0
  ${If} $0 == ${BST_CHECKED}
    EnableWindow $NextBtn 1
  ${Else}
    EnableWindow $NextBtn 0
  ${EndIf}
FunctionEnd

Function FirstLaunchLeave
  ${NSD_GetState} $Agree $0
  ${If} $0 != ${BST_CHECKED}
    Abort
  ${EndIf}
FunctionEnd

; ---- System Dependencies Check -------------------------------------------
Function DependenciesPage
  !insertmacro MUI_HEADER_TEXT "System Dependencies Check" "StockPro checks what it needs before installing"
  nsDialogs::Create 1018
  Pop $Dialog
  SetCtlColors $Dialog ${FG} ${BG}

  ${If} ${AtLeastWin10}
    StrCpy $2 "[OK]  Windows 10 or later"
  ${Else}
    StrCpy $2 "[X]   Windows 10 or later is required"
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 14u $2
  Pop $0
  SetCtlColors $0 ${FG} ${BG}

  ${If} ${RunningX64}
    StrCpy $2 "[OK]  64-bit Windows"
  ${Else}
    StrCpy $2 "[OK]  32-bit Windows"
  ${EndIf}
  ${NSD_CreateLabel} 0 18u 100% 14u $2
  Pop $0
  SetCtlColors $0 ${FG} ${BG}

  Call DetectWebview2
  ${If} $Webview2 != ""
    StrCpy $2 "[OK]  Microsoft Edge WebView2 Runtime $Webview2"
  ${Else}
    StrCpy $2 "[+]   Microsoft Edge WebView2 Runtime will be installed (needs internet)"
  ${EndIf}
  ${NSD_CreateLabel} 0 36u 100% 14u $2
  Pop $0
  SetCtlColors $0 ${FG} ${BG}

  ${GetRoot} "$INSTDIR" $3
  ${DriveSpace} "$3\" "/D=F /S=M" $4
  ${NSD_CreateLabel} 0 54u 100% 14u "[OK]  Free space on $3 : $4 MB (StockPro needs about 40 MB)"
  Pop $0
  SetCtlColors $0 ${FG} ${BG}

  ${NSD_CreateLabel} 0 82u 100% 30u "An internet connection is needed for live NSE market data while you use StockPro."
  Pop $0
  SetCtlColors $0 "94A3B8" ${BG}
  nsDialogs::Show
FunctionEnd

Function DetectWebview2
  StrCpy $Webview2 ""
  ${If} ${RunningX64}
    SetRegView 64
    ReadRegStr $Webview2 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WV2_GUID}" "pv"
  ${Else}
    ReadRegStr $Webview2 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WV2_GUID}" "pv"
  ${EndIf}
  ${If} $Webview2 == ""
    ReadRegStr $Webview2 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WV2_GUID}" "pv"
  ${EndIf}
  ${If} $Webview2 == "0.0.0.0"
    StrCpy $Webview2 ""
  ${EndIf}
FunctionEnd

Function .onInit
  InitPluginsDir
  File "/oname=$PLUGINSDIR\bull96.bmp" "resources\bull96.bmp"
  !if "${ARCH}" != "386"
    ${IfNot} ${RunningX64}
      MessageBox MB_OK|MB_ICONSTOP "This is the 64-bit installer. Please download the 32-bit StockPro installer for this PC."
      Quit
    ${EndIf}
    SetRegView 64
  !endif
FunctionEnd

; ---- Install ----------------------------------------------------------------
Section "StockPro" SecMain
  SetShellVarContext all
  Call DetectWebview2
  ${If} $Webview2 == ""
    DetailPrint "Installing Microsoft Edge WebView2 Runtime"
    SetOutPath "$PLUGINSDIR\wv2"
    File "/oname=MicrosoftEdgeWebview2Setup.exe" "${WEBVIEW2_BOOTSTRAPPER}"
    ExecWait '"$PLUGINSDIR\wv2\MicrosoftEdgeWebview2Setup.exe" /silent /install'
  ${EndIf}

  SetOutPath "$INSTDIR"
  File "/oname=${EXE}" "${BINARY}"
  File "/oname=StockPro.ico" "..\icon.ico"
  CreateShortcut "$SMPROGRAMS\${PRODUCT}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\StockPro.ico"
  CreateShortcut "$DESKTOP\${PRODUCT}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\StockPro.ico"

  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKLM "${UNINST_KEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\StockPro.ico"
  WriteRegStr HKLM "${UNINST_KEY}" "URLInfoAbout" "https://www.orbpro.in"
  WriteRegStr HKLM "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKLM "${UNINST_KEY}" "EstimatedSize" "$0"
SectionEnd

; ---- Uninstall --------------------------------------------------------------
Function un.onInit
  !if "${ARCH}" != "386"
    SetRegView 64
  !endif
  InitPluginsDir
FunctionEnd

Function un.ConfirmPage
  !insertmacro MUI_HEADER_TEXT "Uninstall StockPro" "Remove StockPro from this computer"
  nsDialogs::Create 1018
  Pop $Dialog
  SetCtlColors $Dialog ${FG} ${BG}
  ${NSD_CreateIcon} 0 0 32u 32u ""
  Pop $0
  ${NSD_SetIconFromInstaller} $0 $1

  ${NSD_CreateLabel} 40u 4u 260u 30u "StockPro will be removed from $INSTDIR. Click Uninstall to continue."
  Pop $0
  SetCtlColors $0 ${FG} ${BG}

  ${NSD_CreateCheckbox} 40u 44u 260u 14u "Also delete my settings, watchlist, journal and reports"
  Pop $DeleteDataBox
  SetCtlColors $DeleteDataBox ${FG} ${BG}

  ${NSD_CreateLabel} 40u 62u 260u 28u "Leave this unticked to keep them for a later reinstall. Your licence key is kept unless you tick it."
  Pop $0
  SetCtlColors $0 "94A3B8" ${BG}

  GetDlgItem $0 $HWNDPARENT 1
  SendMessage $0 ${WM_SETTEXT} 0 "STR:Uninstall"
  nsDialogs::Show
FunctionEnd

Function un.ConfirmLeave
  ${NSD_GetState} $DeleteDataBox $DeleteData
FunctionEnd

Section "Uninstall"
  SetShellVarContext all
  ; Close a running StockPro without a Windows prompt.
  nsExec::Exec 'taskkill /F /IM "${EXE}"'
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\StockPro.ico"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${PRODUCT}.lnk"
  Delete "$DESKTOP\${PRODUCT}.lnk"
  DeleteRegKey HKLM "${UNINST_KEY}"

  ${If} $DeleteData == ${BST_CHECKED}
    ; User data lives per user in %APPDATA%\StockPro (settings, journal, licence, webview cache).
    SetShellVarContext current
    RMDir /r "$APPDATA\StockPro"
    SetShellVarContext all
  ${EndIf}
SectionEnd
