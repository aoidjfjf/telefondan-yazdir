# Emülatördeki uygulamayı WebView hata ayıklama kapısından sürer.
import asyncio, base64, json, os, subprocess, sys, time, urllib.request
import websockets
from PIL import Image, ImageDraw
PKG = 'io.github.aoidjfjf.yazdir'
def adb(*a, **k): return subprocess.run(['adb', *a], capture_output=True, text=not k.get('ham'), check=k.get('check', True)).stdout
def shot(n):
    open(n + '.png', 'wb').write(adb('exec-out', 'screencap', '-p', ham=True))
    im = Image.open(n + '.png').convert('RGB'); im.thumbnail((360, 800)); im.save(n + '.jpg', quality=70)
    print('IMG', n, base64.b64encode(open(n + '.jpg', 'rb').read()).decode(), flush=True)
cfg = json.load(open(os.environ['XDG_CONFIG_HOME'] + '/TelefondanYazdir/ayarlar.json'))
async def main():
    adb('root'); adb('wait-for-device'); time.sleep(3)  # okuma izni verebilmek için
    adb('install', '-r', sys.argv[1]); adb('shell', 'am', 'start', '-W', '-n', PKG + '/.MainActivity')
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
        adb('shell', 'pm', 'grant', PKG, 'android.permission.CAMERA')
        await js("$('scan').click()"); time.sleep(6)
        print('KAMERA', await js("[$('cam').hidden,$('video').videoWidth,typeof jsQR,$('pairMsg').textContent]")); shot('kamera'); await js("$('camNo').click()")
        await js("window.SAY=[];{const s=say;say=(t,b)=>{SAY.push(t);s(t,b)}}")
        ekle = """(async()=>{const c=document.createElement('canvas');c.width=2400;c.height=3000;const x=c.getContext('2d');
          for(let i=0;i<9000;i++){x.fillStyle=`hsl(${Math.random()*360} 80% 60%)`;x.fillRect(Math.random()*2400,Math.random()*3000,90,90)}
          const f=new File([await toBlob(c)],'foto.jpg',{type:'image/jpeg'});await addFiles([f]);resize(sel,120)})()"""
        async def bas(ad, ip):
            assert await js(f"gotQR('http://{ip}:8631/#{cfg['key']}.{cfg['secret']}')")
            await js('SAY.length=0'); await js(ekle)
            if ad == 'wifi': time.sleep(4); shot('duzen')
            await js("$('go').onclick()")
            s = await js('SAY'); print('SONUC', ad, [x for x in s if '%' not in x], 'yol:', {x.split('…')[0] for x in s if '%' in x}, flush=True)
            assert s[-1].startswith('Yazıcıya gönderildi'), s
        await bas('wifi', '10.0.2.2'); shot('bitti')
        await bas('internet', '10.0.2.99')
        # Paylaş menüsünden PDF
        im = Image.new('RGB', (1240, 1754), '#dfd'); ImageDraw.Draw(im).text((200, 300), 'PAYLASILAN PDF', fill='black', font_size=90); im.save('p.pdf', resolution=150)
        adb('push', 'p.pdf', '/sdcard/Download/p.pdf'); adb('shell', 'content', 'call', '--method', 'scan_volume', '--uri', 'content://media', '--arg', 'external_primary', check=False); time.sleep(3)
        q = adb('shell', 'content', 'query', '--uri', 'content://media/external/file', '--projection', '_id:_display_name', check=False)
        i = [l.split('_id=')[1].split(',')[0] for l in q.splitlines() if '_display_name=p.pdf' in l]
        print('medya', i)
        print(adb('shell', 'am', 'start', '-a', 'android.intent.action.SEND', '-d', f'content://media/external/file/{i[0]}', '-t', 'application/pdf', '--eu', 'android.intent.extra.STREAM', f'content://media/external/file/{i[0]}', '--grant-read-uri-permission', '-n', PKG + '/.MainActivity', check=False))
        time.sleep(8); print('PAYLAS', await js("[pages.length,pages[0]?.ad,$('msg').textContent]")); shot('paylas')
        assert await js('pages.length') == 1
        print('OLAYLAR', adb('shell', 'logcat', '-d', '-s', 'UriGrantsManager:*', 'ActivityManager:W', 'System.err:*', check=False)[-1500:])
asyncio.run(main())
