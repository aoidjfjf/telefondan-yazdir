# Emülatördeki uygulamayı WebView hata ayıklama kapısından sürer.
import asyncio, base64, json, os, subprocess, sys, time, urllib.request
import websockets
from PIL import Image
PKG = 'com.telefondanyazdir.app'; ANA = PKG + '/io.github.aoidjfjf.yazdir.MainActivity'
def adb(*a, **k): return subprocess.run(['adb', *a], capture_output=True, text=not k.get('ham'), check=k.get('check', True)).stdout
def shot(n):
    open(n + '.png', 'wb').write(adb('exec-out', 'screencap', '-p', ham=True))
    im = Image.open(n + '.png').convert('RGB'); im.thumbnail((360, 800)); im.save(n + '.jpg', quality=70)
    print('IMG', n, base64.b64encode(open(n + '.jpg', 'rb').read()).decode(), flush=True)
cfg = json.load(open(os.environ['XDG_CONFIG_HOME'] + '/TelefondanYazdir/ayarlar.json'))
async def main():
    adb('install', '-r', sys.argv[1]); adb('shell', 'am', 'start', '-W', '-n', ANA)
    for _ in range(30):
        pid = adb('shell', 'pidof', PKG, check=False).strip()
        if pid:
            adb('forward', 'tcp:9222', 'localabstract:webview_devtools_remote_' + pid, check=False)
            try:
                t = [x for x in json.load(urllib.request.urlopen('http://127.0.0.1:9222/json', timeout=3)) if 'yazdir' in x['url']]
                if t: break
            except Exception: pass
        time.sleep(2)
    async with websockets.connect(t[0]['webSocketDebuggerUrl'], max_size=None) as ws:
        n = 0
        async def js(e):
            nonlocal n; n += 1
            await ws.send(json.dumps({'id': n, 'method': 'Runtime.evaluate', 'params': {'expression': e, 'awaitPromise': True, 'returnByValue': True}}))
            while True:
                r = json.loads(await asyncio.wait_for(ws.recv(), 200))
                if r.get('id') == n:
                    if 'exceptionDetails' in r['result']: raise Exception(r['result']['exceptionDetails'])
                    return r['result']['result'].get('value')
        print('sürüm', await js('navigator.userAgent')); time.sleep(3); shot('esles')
        # WiFi yazıcı duyurusu: ikinci uygulama aynı cihazda kendini yazıcı diye tanıtır
        adb('install', '-r', sys.argv[2]); adb('shell', 'am', 'start', '-W', '-n', 'dene.paylas/.Duyur'); time.sleep(12)
        adb('shell', 'am', 'start', '-n', ANA); time.sleep(2)
        await js("$('pcard').click()"); time.sleep(9); print('BULUNAN', await js("$('dlg').innerText.replace(/\\n+/g,' | ')")); shot('yazici'); print('NSD', adb('shell','logcat','-d','-s','Yazdir:*').replace(chr(10),' ## ')); await js("shut()")
        adb('shell', 'pm', 'grant', PKG, 'android.permission.CAMERA')
        await js("$('tiles').querySelector('[data-t=tara]').click()"); time.sleep(7)
        print('KAMERA', await js("[$('cam').hidden,$('video').videoWidth,$('video').videoHeight,!!window.ImageCapture]"))
        await js("$('shot').click()"); time.sleep(7); shot('tara'); print('CEKIM', await js("[$('quad').hidden,$('qimg').width,$('msg').textContent]"))
        await js("$('qok').click()"); time.sleep(5); await js("$('camOk').click()"); time.sleep(1); shot('taranan'); print('TARANAN', await js("[pages.length,pages[0]?.ad]"))
        await js("window.confirm=()=>true;geri()")
        await js("window.SAY=[];{const s=say;say=(t,b)=>{SAY.push(t);s(t,b)}}")
        ekle = """(async()=>{const c=document.createElement('canvas');c.width=2400;c.height=3000;const x=c.getContext('2d');
          for(let i=0;i<9000;i++){x.fillStyle=`hsl(${Math.random()*360} 80% 60%)`;x.fillRect(Math.random()*2400,Math.random()*3000,90,90)}
          const f=new File([await toBlob(c)],'foto.jpg',{type:'image/jpeg'});await addFiles([f]);resize(sel,120)})()"""
        async def bas(ad, ip):
            if ip: assert await js(f"gotQR('http://{ip}:8631/#{cfg['key']}.{cfg['secret']}')")
            await js('SAY.length=0'); await js(ekle)
            if ad == 'wifi': time.sleep(4); shot('duzen')
            await js("$('go').onclick()")
            s = await js('SAY'); print('SONUC', ad, [x for x in s if '%' not in x], 'yol:', {x.split('…')[0] for x in s if '%' in x}, flush=True)
            assert s[-1].startswith('Yazıcıya gönderildi'), s
        await bas('wifi', '10.0.2.2'); shot('bitti')
        await bas('internet', '10.0.2.99')
        for ad, kapi in (('wifi-pwg', 8502), ('wifi-pdf', 8501), ('wifi-jpg', 8503)):
            await js("$('pcard').click()")
            await js(f"(()=>{{const f=$('dlg').querySelector('form');f.querySelector('input').value='10.0.2.2:{kapi}';f.requestSubmit()}})()"); time.sleep(4)
            print('SECILEN', await js("[target()?.adres,target()?.ad,$('dim').hidden]")); await bas(ad, '')
        shot('son')
        # Word, Excel ve web sayfası telefonda PDF'e çevrilir
        subprocess.run(['python3', 'test/belge.py', '/tmp'], check=True)
        for ad in ('Sözleşme.docx', 'Satış.xlsx', 'liste.csv', 'not.txt'):
            b = base64.b64encode(open('/tmp/' + ad, 'rb').read()).decode()
            await js(f"addFiles([new File([Uint8Array.from(atob('{b}'),c=>c.charCodeAt(0))],{json.dumps(ad)})])"); time.sleep(3)
            print('BELGE', ad, await js("[pages.length,pages[0]?.yatay,$('msg').textContent]"), flush=True)
            if ad[0] == 'S': shot('belge' + ad[-4:-1])
            if not await js("pages.length"): print('NSD', adb('shell', 'logcat', '-d', '-t', '200', '*:W').replace(chr(10), ' ## ')[-6000:])
            assert await js("pages.length") == {'Sözleşme.docx': 3, 'Satış.xlsx': 3}.get(ad, 1); await js("geri()")
        await js("Yerel.web()"); time.sleep(4); adb('shell', 'input', 'text', 'example.com'); time.sleep(2)
        en, boy = map(int, adb('shell', 'wm', 'size').split()[-1].split('x'))
        for i in range(4):   # önce klavyedeki tuş, olmazsa donanım Enter'ı
            if i == 0 and '16' in adb('shell', 'getprop', 'ro.build.version.release'): adb('shell', 'input', 'tap', str(int(en * .935)), str(int(boy * .925)))
            else: adb('shell', 'input', 'keyevent', '66')
            time.sleep(8); adb('shell', 'uiautomator', 'dump', '/sdcard/u.xml'); x = adb('shell', 'cat', '/sdcard/u.xml')
            if 'https://example.com' in x: break
        print('WEB tuş', i); shot('web')
        import re
        m = re.search(r'text="Bu sayfayı yazdır"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', x, re.I); a = list(map(int, m.groups()))
        adb('shell', 'input', 'tap', str((a[0] + a[2]) // 2), str((a[1] + a[3]) // 2)); time.sleep(6)
        print('WEB', await js("[pages.length,pages[0]?.ad,$('msg').textContent]")); shot('websayfa'); assert await js("pages.length"); await js("geri()")
        # Chrome'dan "Paylaş": bağlantı küçük tarayıcıda, düz metin yazı penceresinde açılır
        adb('shell', 'am', 'start', '-n', ANA, '-a', 'android.intent.action.SEND', '-t', 'text/plain', '--es', 'android.intent.extra.TEXT', "'Örnek https://example.com/'"); time.sleep(8); shot('paylaslink')
        adb('shell', 'input', 'keyevent', '4'); time.sleep(2)
        adb('shell', 'am', 'start', '-n', ANA, '-a', 'android.intent.action.SEND', '-t', 'text/plain', '--es', 'android.intent.extra.TEXT', "'Merhaba dünya'"); time.sleep(3)
        print('WEB metin', await js("$('dlg').querySelector('textarea')?.value")); assert await js("$('dlg').querySelector('textarea').value") == 'Merhaba dünya'; await js('shut()')
        # Foto kâğıdı, yüksek kalite, kenarsız (PWG yazıcı)
        await js("$('pcard').click()"); await js("(()=>{const f=$('dlg').querySelector('form');f.querySelector('input').value='10.0.2.2:8502';f.requestSubmit()})()"); time.sleep(4)
        print('SECENEK', await js("JSON.stringify(target())")); await js(ekle)
        await js("$('kagit').value='f10';$('kagit').onchange({target:$('kagit')});$('tur').selectedIndex=$('tur').options.length-1;$('kalite').selectedIndex=$('kalite').options.length-1"); time.sleep(1); shot('foto10')
        await js("$('go').onclick()"); s = await js("$('msg').textContent"); print('FOTO', s); assert '✓' in s
        await js("$('kagit').value='a4';$('kagit').onchange({target:$('kagit')});kv.set('secili','pc')")
        # Başka uygulamadan Paylaş ile gelen PDF
        adb('shell', 'am', 'start', '-n', 'dene.paylas/.Paylas')
        time.sleep(8); print('PAYLAS', await js("[pages.length,pages[0]?.ad,$('msg').textContent]")); shot('paylas')
        assert await js('pages.length') == 2
        await js("$('go').onclick()"); print('PAYLAS BASILDI', await js("$('msg').textContent"))
        if os.environ.get('MAGAZA'): await magaza(js)
async def magaza(js):
    # Mağaza görselleri: gerçek uygulama, örnek içerikle, tam boy ekran
    adb('shell', 'wm', 'size', '1080x2160'); adb('shell', 'wm', 'density', '440'); adb('shell', 'settings', 'put', 'global', 'sysui_demo_allowed', '1')
    for k in ('enter', 'clock -e hhmm 0941', 'battery -e level 100 -e plugged false', 'network -e wifi show -e level 4 -e fully true', 'notifications -e visible false'):
        adb('shell', 'am broadcast -a com.android.systemui.demo -e command ' + k)
    async def cek(n):
        time.sleep(3); open('m.png', 'wb').write(adb('exec-out', 'screencap', '-p', ham=True)); Image.open('m.png').convert('RGB').save('m.jpg', quality=88)
        b = base64.b64encode(open('m.jpg', 'rb').read()).decode()
        for i in range(0, len(b), 6000): print('PAR', 'mag_' + n, b[i:i + 6000], flush=True)
    async def koy(f, ad):
        b = base64.b64encode(open(f, 'rb').read()).decode()
        await js("window.confirm=()=>true;pages=[];sel=null;cur=0;draw();say('')"); await js(f"addFiles([new File([Uint8Array.from(atob('{b}'),c=>c.charCodeAt(0))],{json.dumps(ad)},{{type:'{'image/jpeg' if f.endswith('jpg') else ''}'}})])"); time.sleep(3)
    subprocess.run(['python3', 'test/foto.py', '/tmp/f.jpg'], check=True)
    await js("pages=[];draw();say('');kv.set('son',[]);kv.set('yazicilar',[{ad:'Ofis yazıcısı',adres:'ipp://192.168.1.44:631/ipp/print',renk:true,cift:true,kagitlar:['iso_a4_210x297mm','iso_a5_148x210mm','na_index-4x6_4x6in'],turler:['stationery','photographic-glossy'],kaliteler:['3','4','5'],kenarsiz:true}]);kv.set('secili','ipp://192.168.1.44:631/ipp/print');card();draw()"); await cek('ana')
    await koy('/tmp/f.jpg', 'Tatil.jpg'); await js("[...document.querySelectorAll('button')].find(b=>b.textContent==='Yarım sayfa')?.click()"); await cek('foto')
    await js("$('kagitRow').scrollIntoView({block:'center'})"); await cek('ayar'); await js('scrollTo(0,0)')
    await koy('/tmp/Sözleşme.docx', 'Kira sözleşmesi.docx'); await cek('belge')
    await js("(()=>{pages=[];draw();$('pcard').click();const f=yaziciBulundu;yaziciBulundu=()=>{};f({ad:'Salon yazıcısı',adres:'ipp://192.168.1.52:631/ipp/print'});f({ad:'Çalışma odası',adres:'ipp://192.168.1.60:631/ipp/print'})})()"); await cek('yazici'); await js('shut()')
asyncio.run(main())
