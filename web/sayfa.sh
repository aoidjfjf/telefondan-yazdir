#!/bin/bash
# GitHub Pages sayfasını (docs/) web/phone.html dosyasından üretir.
set -euo pipefail
cd "$(dirname "$0")/.."; rm -rf docs; mkdir docs; cp -r web/lib web/icon.png web/gizlilik.html docs/; rm -f docs/lib/{docx-preview,jszip,xlsx}* docs/lib/tablo.js; touch docs/.nojekyll
csp="default-src 'self'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; media-src 'self' blob:; worker-src 'self' blob:; connect-src 'self' blob: https://yazdir.ovelioapp.com https://ppng.io; base-uri 'none'; form-action 'none'"
sed "s#<meta charset=\"utf-8\">#&\n<meta http-equiv=\"Content-Security-Policy\" content=\"$csp\">\n<meta name=\"yol\" content=\"internet\">#" web/phone.html > docs/index.html
cat > docs/manifest.json <<'J'
{"name":"Telefondan Yazdır","short_name":"Yazdır","start_url":"./","scope":"./","display":"standalone","background_color":"#f4f6f5","theme_color":"#0f5c4d","icons":[{"src":"icon.png","sizes":"256x256","type":"image/png"}]}
J
