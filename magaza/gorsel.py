# Uygulamanın gerçek ekran görüntülerinden mağaza görselleri üretir.
# gorsel.py play|ios ekran_klasörü çıktı_klasörü   (ekranlar: ana, foto, belge, yazici, ayar/metin .jpg)
import base64, os, sys
from playwright.sync_api import sync_playwright
tur, gir, cik = sys.argv[1:4]; os.makedirs(cik, exist_ok=True); kok = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
W, H, n = (1080, 1920, 1) if tur == 'play' else (1320, 2868, 1.222)
u = lambda f, t='jpeg': f'data:image/{t};base64,' + base64.b64encode(open(f, 'rb').read()).decode()
KART = [('foto', 'Fotoğrafı istediğin boyda bas', 1), ('belge', 'PDF, Word, Excel: hepsi olur', 0), ('ana', 'Web sayfası, metin, taranan belge', 1),
        ('yazici', "WiFi'lı yazıcını kendi bulur" if tur == 'play' else "WiFi'sız yazıcı da olur", 0), ('ayar', 'Kâğıdı ve kaliteyi sen seç', 1) if tur == 'play' else ('metin', 'Yaz ya da yapıştır, bas', 1)]
def sayfa(ekran, yazi, koyu):
    z, y = ('#0f5c4d', '#fff') if koyu else ('#dcebe6', '#0b3f35')
    return f'''<meta charset=utf-8><style>*{{box-sizing:border-box;margin:0}}body{{width:{W}px;height:{H}px;background:{z};overflow:hidden;font-family:'Inter Display',Inter}}
    h1{{color:{y};font-size:{92 * n}px;line-height:1.08;letter-spacing:-.025em;font-weight:700;padding:{96 * n}px {80 * n}px 0;height:{372 * n}px;text-wrap:balance}}
    .t{{position:absolute;left:{W * .11}px;right:{W * .11}px;top:{400 * n}px;border-radius:{64 * n}px;border:{14 * n}px solid #14201d;background:#14201d;overflow:hidden}}img{{display:block;width:100%;border-radius:{50 * n}px}}</style>
    <h1>{yazi}</h1><div class=t><img src="{u(f'{gir}/{ekran}.jpg')}"></div>'''
def kapak():
    return f'''<meta charset=utf-8><style>*{{box-sizing:border-box;margin:0}}body{{width:1024px;height:500px;background:#0f5c4d;overflow:hidden;font-family:'Inter Display',Inter;position:relative}}
    h1{{position:absolute;left:64px;top:128px;width:500px;color:#fff;font-size:76px;line-height:1.02;letter-spacing:-.03em;font-weight:700}}p{{position:absolute;left:66px;top:308px;width:430px;color:#c0e4da;font-size:30px;line-height:1.3}}
    .y{{position:absolute;left:592px;top:194px;width:372px;height:172px;background:#fff;border-radius:34px}}.y i{{position:absolute;right:34px;top:32px;width:30px;height:30px;border-radius:50%;background:#0f5c4d}}
    .u{{position:absolute;left:660px;top:72px;width:236px;height:130px;background:#c0e4da}}.a{{position:absolute;left:640px;top:290px;width:276px;height:12px;border-radius:6px;background:#0b3f35}}.k{{position:absolute;left:660px;top:296px;width:236px;height:230px;background:#fff;border:12px solid #fff;border-top:0;overflow:hidden}}.k img{{width:100%;margin-top:-92px}}</style>
    <h1>Telefondan Yazdır</h1><p>WiFi'lı ya da WiFi'sız yazıcıya</p><div class=u></div><div class=y><i></i></div><div class=a></div><div class=k><img src="{u(f'{gir}/tatil.jpg')}"></div>'''
with sync_playwright() as pw:
    b = pw.chromium.launch(); s = b.new_page(viewport={'width': W, 'height': H})
    for i, (e, y, k) in enumerate(KART, 1): s.set_content(sayfa(e, y, k)); s.wait_for_timeout(300); s.screenshot(path=f'{cik}/{i}-{e}.png')
    if tur == 'play':
        s.set_viewport_size({'width': 1024, 'height': 500}); s.set_content(kapak()); s.wait_for_timeout(300); s.screenshot(path=f'{cik}/one-cikan-gorsel-1024x500.png')
        from PIL import Image
        Image.open(kok + '/ios/ikon.png').convert('RGB').resize((512, 512), Image.LANCZOS).save(f'{cik}/ikon-512.png')
