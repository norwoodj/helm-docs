$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$pluginDir = $env:HELM_PLUGIN_DIR
if (-not $pluginDir) {
    throw "HELM_PLUGIN_DIR is not set"
}

$repo = "https://github.com/norwoodj/helm-docs"
$version = (Select-String -Path (Join-Path $pluginDir "plugin.yaml") -Pattern '^version:\s*"?([^"\s]+)"?').Matches[0].Groups[1].Value

switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { $arch = "x86_64" }
    "ARM64" { $arch = "arm64" }
    default { throw "unsupported architecture: $env:PROCESSOR_ARCHITECTURE" }
}

$archive = "helm-docs_${version}_Windows_${arch}.tar.gz"
$url = "$repo/releases/download/v$version"

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ([System.IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Host "Downloading $url/$archive"
    Invoke-WebRequest -UseBasicParsing -Uri "$url/$archive" -OutFile (Join-Path $tmp $archive)
    $checksums = Join-Path $pluginDir "checksums.txt"
    if (-not (Test-Path -LiteralPath $checksums)) {
        $checksums = Join-Path $tmp "checksums.txt"
        Invoke-WebRequest -UseBasicParsing -Uri "$url/checksums.txt" -OutFile $checksums
    }

    $expected = Get-Content -LiteralPath $checksums |
        Where-Object { ($_ -split '\s+')[1] -eq $archive } |
        ForEach-Object { ($_ -split '\s+')[0] }
    $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $archive)).Hash.ToLower()
    if (-not $expected -or $expected -ne $actual) {
        throw "checksum mismatch for $archive"
    }

    tar -xzf (Join-Path $tmp $archive) -C $tmp helm-docs.exe
    if ($LASTEXITCODE -ne 0) {
        throw "failed to extract $archive"
    }

    $binDir = Join-Path $pluginDir "bin"
    New-Item -ItemType Directory -Force -Path $binDir | Out-Null
    Move-Item -Force (Join-Path $tmp "helm-docs.exe") (Join-Path $binDir "helm-docs.exe")
    Write-Host "Installed helm-docs $version to $binDir"
}
finally {
    Remove-Item -Recurse -Force $tmp
}
