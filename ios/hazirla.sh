#!/bin/bash
# Xcode projesini üretir (Mac'te; xcodegen gerekir): ios/hazirla.sh && open ios/Yazdir.xcodeproj
set -euo pipefail
cd "$(dirname "$0")"; rm -rf uretilen Yazdir.xcodeproj; mkdir -p uretilen/www uretilen/Assets.xcassets/{AppIcon.appiconset,Zemin.colorset}
cp -r ../web/phone.html ../web/icon.png ../web/lib uretilen/www/
cp ikon.png uretilen/Assets.xcassets/AppIcon.appiconset/ikon.png
i='"info":{"author":"xcode","version":1}'
echo "{$i}" > uretilen/Assets.xcassets/Contents.json
echo "{\"images\":[{\"filename\":\"ikon.png\",\"idiom\":\"universal\",\"platform\":\"ios\",\"size\":\"1024x1024\"}],$i}" > uretilen/Assets.xcassets/AppIcon.appiconset/Contents.json
r() { echo "\"color\":{\"color-space\":\"srgb\",\"components\":{\"red\":\"$1\",\"green\":\"$2\",\"blue\":\"$3\",\"alpha\":\"1.000\"}}"; }
echo "{\"colors\":[{\"idiom\":\"universal\",$(r 0xF4 0xF6 0xF5)},{\"idiom\":\"universal\",\"appearances\":[{\"appearance\":\"luminosity\",\"value\":\"dark\"}],$(r 0x10 0x16 0x14)}],$i}" > uretilen/Assets.xcassets/Zemin.colorset/Contents.json
xcodegen generate -q
