# Install bytedesk-cli on Windows from GitHub Releases.
#   irm https://raw.githubusercontent.com/Bytedesk/bytedesk-cli/main/scripts/install.ps1 | iex
$ErrorActionPreference = "Stop"
$Repo = "Bytedesk/bytedesk-cli"
$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }

$Release = Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest"
$Version = $Release.tag_name.TrimStart("v")
$Asset = "bytedesk_${Version}_windows_${Arch}.zip"
$Url = "https://github.com/$Repo/releases/download/v$Version/$Asset"

$Dir = Join-Path $env:LOCALAPPDATA "bytedesk-cli"
New-Item -ItemType Directory -Force -Path $Dir | Out-Null
$Zip = Join-Path $env:TEMP $Asset
Invoke-WebRequest -Uri $Url -OutFile $Zip
Expand-Archive -Path $Zip -DestinationPath $Dir -Force
Remove-Item $Zip

$Bin = Join-Path $Dir "bytedesk.exe"
Write-Host "installed $Bin ($Version)"
Write-Host "add $Dir to your PATH if it is not already there."
