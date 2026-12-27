Option Explicit
On Error Resume Next

Dim shell, files, root, pythonw, guardian, quote, status
Set shell = CreateObject("WScript.Shell")
Set files = CreateObject("Scripting.FileSystemObject")
If Err.Number <> 0 Then WScript.Quit 1

root = files.GetParentFolderName(WScript.ScriptFullName)
guardian = files.BuildPath(root, "monai_guardian.pyw")
If Not files.FileExists(guardian) Then WScript.Quit 2
shell.CurrentDirectory = root
If Err.Number <> 0 Then WScript.Quit 2

pythonw = shell.ExpandEnvironmentStrings("%LOCALAPPDATA%") & "\Programs\Python\Python312\pythonw.exe"
If Not files.FileExists(pythonw) Then pythonw = "pythonw.exe"
quote = Chr(34)

' Keep the scheduled task active and forward Python's exit status for its restart policy.
status = shell.Run(quote & pythonw & quote & " " & quote & guardian & quote, 0, True)
If Err.Number <> 0 Then WScript.Quit 3
WScript.Quit status
