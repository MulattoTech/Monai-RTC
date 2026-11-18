Set WshShell = CreateObject("WScript.Shell")
WshShell.CurrentDirectory = "C:\Tools\Dev\BabyCam"
WshShell.Run "pythonw.exe ""C:\Tools\Dev\BabyCam\monai_guardian.pyw""", 0, False
