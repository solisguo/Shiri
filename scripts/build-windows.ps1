$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root
$target = 'x86_64-pc-windows-msvc'
$env:CARGO_TARGET_DIR = Join-Path $root 'desktop\target'
if (-not $env:RUSTFLAGS -and -not $env:CARGO_ENCODED_RUSTFLAGS) {
    $env:CARGO_ENCODED_RUSTFLAGS = @("--remap-path-prefix=$HOME=home", "--remap-path-prefix=$root=shiri", "--remap-path-prefix=$env:CARGO_TARGET_DIR=build") -join [char]31
}
$out = Join-Path $root 'dist\Shiri'
New-Item -Path $out -ItemType Directory -Force | Out-Null
cargo build --release --locked --manifest-path desktop/Cargo.toml --target $target
if ($LASTEXITCODE -ne 0) { throw 'Rust build failed' }
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -buildvcs=false '-ldflags=-s -w' -o "$out\shiri-service.exe" .
if ($LASTEXITCODE -ne 0) { throw 'Service build failed' }
Copy-Item "$env:CARGO_TARGET_DIR\$target\release\Shiri.exe" -Destination $out -Force
Copy-Item 'web\fonts\OFL.txt','native\LICENSE-LUCIDE.txt','scripts\open-web.cmd' -Destination $out -Force
Compress-Archive -Path "$out\Shiri.exe","$out\shiri-service.exe","$out\OFL.txt","$out\LICENSE-LUCIDE.txt","$out\open-web.cmd" -DestinationPath 'dist\Shiri-windows-x64.zip' -Force
Write-Output 'Built dist\Shiri-windows-x64.zip'
