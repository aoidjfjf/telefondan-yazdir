#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"; w=$(mktemp -d); bt=$(ls -d "$ANDROID_HOME"/build-tools/3[4-6]* | sort -V | tail -1); aj=$(ls "$ANDROID_HOME"/platforms/android-3[4-6]/android.jar | sort -V | head -1)
mkdir "$w/as" "$w/c"; python3 -c "
from PIL import Image, ImageDraw
i=[Image.new('RGB',(1240,1754),c) for c in ('#dfd','#ddf')]
for n,p in enumerate(i): ImageDraw.Draw(p).text((200,300),'PAYLASILAN PDF %d'%(n+1),fill='black',font_size=90)
i[0].save('$w/as/p.pdf',save_all=True,append_images=i[1:],resolution=150)"
"$bt/aapt2" link -o "$w/a.apk" -I "$aj" --manifest AndroidManifest.xml -A "$w/as" -0 pdf
javac --release 11 -encoding UTF-8 -cp "$aj" -d "$w/c" $(find src -name '*.java')
"$bt/d8" --min-api 29 --lib "$aj" --output "$w" $(find "$w/c" -name '*.class'); (cd "$w" && zip -q a.apk classes.dex)
"$bt/zipalign" -f 4 "$w/a.apk" "$1"
