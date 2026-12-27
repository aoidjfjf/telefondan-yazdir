# Sayfayı iPhone taklidi yapan Safari motorunda (WebKit) dener: iphone.py adres
import json, os, sys, base64
from playwright.sync_api import sync_playwright
from PIL import Image, ImageDraw
im = Image.effect_noise((1500, 2000), 80).convert('RGB'); ImageDraw.Draw(im).rectangle((300, 300, 1200, 900), fill='red'); im.save('foto.jpg')
a = [Image.new('RGB', (1240, 1754), c) for c in ('#dfd', '#ddf')]
for n, p in enumerate(a): ImageDraw.Draw(p).text((200, 300), 'IPHONE PDF %d' % (n + 1), fill='black', font_size=90)
a[0].save('b.pdf', save_all=True, append_images=a[1:], resolution=150)
cfg = json.load(open(os.environ['XDG_CONFIG_HOME'] + '/TelefondanYazdir/ayarlar.json'))
with sync_playwright() as pw:
    b = pw.webkit.launch(); c = b.new_context(**pw.devices['iPhone 13']); p = c.new_page(); err = []
    p.on('requestfailed', lambda r: err.append(r.method + ' ' + r.url[:60] + ' ' + str(r.failure)))
    p.on('pageerror', lambda e: err.append(str(e))); p.on('console', lambda m: m.type == 'error' and err.append(m.text))
    def shot(n):
        p.screenshot(path=n + '.png'); i = Image.open(n + '.png').convert('RGB'); i.thumbnail((390, 850)); i.save(n + '.jpg', quality=70)
        print('IMG', n, base64.b64encode(open(n + '.jpg', 'rb').read()).decode(), flush=True)
    p.goto(sys.argv[1]); p.wait_for_selector('#scan:visible'); shot('ip1')
    # kare kodu paneldeki resimden okut
    from urllib.request import urlopen
    open('qr.png', 'wb').write(urlopen('http://localhost:8631/pc/qr.png').read())
    p.set_input_files('#qrFile', 'qr.png'); p.wait_for_selector('#home:visible', timeout=20000); print('KOD OKUNDU')
    def bas(ad, fs, sb):
        p.set_input_files('#file', fs); p.wait_for_selector('#edit:visible'); p.wait_for_selector('#go:enabled')
        if sb: p.click('[data-v=sb]')
        p.wait_for_timeout(2500); shot(ad); p.click('#go'); m = ''
        for _ in range(320):
            p.wait_for_timeout(500); m = p.inner_text('#msg')
            if '✓' in m or 'bad' in (p.get_attribute('#msg', 'class') or ''): break
        print('SONUC', ad, m, 'HATALAR', err, flush=True); assert m.startswith('Yazıcıya gönderildi'), m
    bas('ip2', ['foto.jpg'], False)
    p.reload(); p.wait_for_selector('#home:visible')
    bas('ip3', ['b.pdf', 'foto.jpg'], True)
    print('HATALAR', err)
