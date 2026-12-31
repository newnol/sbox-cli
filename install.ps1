$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSVersion.Major -lt 6) { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 }
$repo = 'https://github.com/newnol/sbox-cli'
$version = $env:SBXH_VERSION
$dest = $env:SBXH_INSTALL_DIR
if (-not $dest) { $dest = Join-Path $env:LOCALAPPDATA 'Programs\sbxh' }
$archName = $env:PROCESSOR_ARCHITEW6432
if (-not $archName) { $archName = $env:PROCESSOR_ARCHITECTURE }
switch ($archName) { AMD64 { $arch = 'amd64' } ARM64 { $arch = 'arm64' } default { throw "Unsupported architecture: $archName" } }
if (-not $version) {
  $version = (Invoke-RestMethod -Uri 'https://api.github.com/repos/newnol/sbox-cli/releases/latest' -Headers @{ 'User-Agent' = 'sbxh-installer' }).tag_name
}
if ($version -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { throw 'Invalid or unavailable release version' }
$asset = "sbxh-windows-$arch.exe"
$base = "$repo/releases/download/$version"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  $binary = Join-Path $tmp $asset
  $sums = Join-Path $tmp 'SHA256SUMS'
  Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile $binary
  Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile $sums
  $pattern = '^([0-9a-fA-F]{64})\s+' + [regex]::Escape($asset) + '$'
  $matchesForAsset = @(Get-Content -LiteralPath $sums | Where-Object { $_ -match $pattern })
  if ($matchesForAsset.Count -ne 1) { throw 'Missing or invalid SHA-256 checksum' }
  $expected = ($matchesForAsset[0] -split '\s+')[0]
  if ((Get-FileHash -LiteralPath $binary -Algorithm SHA256).Hash -ine $expected) { throw 'SHA-256 mismatch; refusing installation' }
  New-Item -ItemType Directory -Path $dest -Force | Out-Null
  $dest = (Resolve-Path -LiteralPath $dest).Path
  $target = Join-Path $dest 'sbxh.exe'
  Copy-Item -LiteralPath $binary -Destination $target -Force
  & $target --version
  if ($LASTEXITCODE -ne 0) { throw 'Installed executable did not start successfully' }
  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (($userPath -split ';') -notcontains $dest) {
    [Environment]::SetEnvironmentVariable('Path', ((@($userPath, $dest) | Where-Object { $_ }) -join ';'), 'User')
  }
  if (($env:Path -split ';') -notcontains $dest) { $env:Path = "$dest;$env:Path" }
  Write-Host "Installed to $target"
} finally { Remove-Item -LiteralPath $tmp -Recurse -Force }
