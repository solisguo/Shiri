#!/bin/zsh
set -euo pipefail
cd "${0:A:h:h}"
export PATH="$HOME/.local/bin:$HOME/.cargo/bin:$HOME/.goenv/shims:/opt/homebrew/bin:/usr/local/bin:$PATH"
export MACOSX_DEPLOYMENT_TARGET=14.0
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$PWD/desktop/target}"
# Keep absolute development paths out of panic messages in the packaged app.
if [[ -z "${RUSTFLAGS:-}" && -z "${CARGO_ENCODED_RUSTFLAGS:-}" ]]; then
  export CARGO_ENCODED_RUSTFLAGS="--remap-path-prefix=$HOME=home"$'\x1f'"--remap-path-prefix=$PWD=shiri"$'\x1f'"--remap-path-prefix=$CARGO_TARGET_DIR=build"
fi
output="${1:-$PWD/dist/Shiri.app}"
if [[ "$output" != /*.app || -e "$output" ]]; then
  echo '请使用尚不存在的 .app 绝对路径。' >&2
  exit 1
fi
scratch="$(mktemp -d "${TMPDIR:-/tmp}/shiri-build.XXXXXXXX")"
trap 'rm -rf "$scratch"' EXIT
bundle="$scratch/Shiri.app"
mkdir -p "$bundle/Contents/MacOS" "$bundle/Contents/Resources" "${output:h}"
cp native/Info.plist "$bundle/Contents/"
cp native/Shiri.icns native/LICENSE-LUCIDE.txt web/fonts/OFL.txt "$bundle/Contents/Resources/"
plutil -lint "$bundle/Contents/Info.plist"
archs=("$(uname -m)")
if [[ "${SHIRI_UNIVERSAL:-0}" == 1 ]]; then
  archs=(arm64 x86_64)
fi
for arch in "${archs[@]}"; do
  case "$arch" in
    arm64) target=aarch64-apple-darwin; goarch=arm64 ;;
    x86_64) target=x86_64-apple-darwin; goarch=amd64 ;;
    *) echo "不支持 $arch" >&2; exit 1;;
  esac
  cargo build --release --locked --manifest-path desktop/Cargo.toml --target "$target"
  cp "$CARGO_TARGET_DIR/$target/release/Shiri" "$scratch/ui-$arch"
  CGO_ENABLED=0 GOOS=darwin GOARCH="$goarch" go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$scratch/service-$arch" .
done
lipo -create "$scratch"/ui-* -output "$bundle/Contents/MacOS/Shiri"
lipo -create "$scratch"/service-* -output "$bundle/Contents/Resources/shiri-service"
chmod 755 "$bundle/Contents/MacOS/Shiri" "$bundle/Contents/Resources/shiri-service"
codesign --force --sign - "$bundle/Contents/Resources/shiri-service"
codesign --force --sign - "$bundle"
codesign --verify --strict --deep "$bundle"
mv "$bundle" "$output"
echo "已构建 $output"
