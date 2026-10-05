Set WshShell = CreateObject("WScript.Shell")
WshShell.CurrentDirectory = "C:\Users\Dylan\monai-service"
WshShell.Run """C:\Users\Dylan\AppData\Local\Microsoft\WinGet\Packages\bluenviron.mediamtx_Microsoft.Winget.Source_8wekyb3d8bbwe\mediamtx.exe"" ""C:\Users\Dylan\monai-service\mediamtx.yml""", 0, False
