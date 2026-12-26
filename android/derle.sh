#!/bin/bash
# Kullanım: derle.sh çıktı.apk [--debug-mode]   (imzasız, hizalanmış APK üretir)
set -euo pipefail
cd "$(dirname "$0")"; out=$(realpath -m "$1"); w=$(mktemp -d)
bt=$(ls -d "$ANDROID_HOME"/build-tools/3[4-6]* | sort -V | tail -1); aj=$(ls "$ANDROID_HOME"/platforms/android-3[4-6]/android.jar | sort -V | head -1)
mkdir -p "$w/as/www" "$w/cls" "$w/dex"
cp -r ../web/phone.html ../web/icon.png ../web/lib "$w/as/www/"
"$bt/aapt2" compile --dir res -o "$w/res.zip"
"$bt/aapt2" link -o "$w/a.apk" -I "$aj" --manifest AndroidManifest.xml -A "$w/as" "${@:2}" "$w/res.zip"
javac -encoding UTF-8 --release 11 -cp "$aj" -d "$w/cls" $(find src -name '*.java')
"$bt/d8" --release --min-api 29 --lib "$aj" --output "$w/dex" $(find "$w/cls" -name '*.class')
(cd "$w/dex" && zip -q "$w/a.apk" classes.dex)
"$bt/zipalign" -f 4 "$w/a.apk" "$out"
