#!/bin/bash
# derle.sh çıktı.apk [--debug-mode]   imzasız, hizalanmış APK
# derle.sh çıktı.aab                  imzasız Play Store paketi (BUNDLETOOL=bundletool.jar gerekir)
set -euo pipefail
cd "$(dirname "$0")"; out=$(realpath -m "$1"); w=$(mktemp -d)
bt=$(ls -d "$ANDROID_HOME"/build-tools/3[5-6]* | sort -V | tail -1); aj="$ANDROID_HOME/platforms/android-36/android.jar"
mkdir -p "$w/as/www" "$w/cls" "$w/dex"
cp -r ../web/phone.html ../web/icon.png ../web/lib "$w/as/www/"
"$bt/aapt2" compile --dir res -o "$w/res.zip"
javac -encoding UTF-8 --release 11 -nowarn -cp "$aj" -d "$w/cls" $(find src -name '*.java')
"$bt/d8" --release --min-api 29 --lib "$aj" --output "$w/dex" $(find "$w/cls" -name '*.class')
if [[ "$out" == *.aab ]]; then
  "$bt/aapt2" link --proto-format -o "$w/p.zip" -I "$aj" --manifest AndroidManifest.xml -A "$w/as" "$w/res.zip"
  mkdir "$w/m"; (cd "$w/m" && unzip -q ../p.zip && mkdir -p manifest dex && mv AndroidManifest.xml manifest/ && cp ../dex/classes.dex dex/ && zip -qr ../base.zip .)
  rm -f "$out"; java -jar "$BUNDLETOOL" build-bundle --modules="$w/base.zip" --output="$out"
else
  "$bt/aapt2" link -o "$w/a.apk" -I "$aj" --manifest AndroidManifest.xml -A "$w/as" "${@:2}" "$w/res.zip"
  (cd "$w/dex" && zip -q "$w/a.apk" classes.dex)
  "$bt/zipalign" -f 4 "$w/a.apk" "$out"
fi
