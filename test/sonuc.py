# WiFi yazıcıya gidenleri çözüp küçük resim olarak günlüğe yazar
import glob, subprocess, io, base64
from PIL import Image
for f in glob.glob('/tmp/ip/p*/*.p*') + glob.glob('/tmp/ip/jpg/*.jpg'):
    ad = f.split('/')[3]
    if ad == 'pwg': print(subprocess.run(['/tmp/rd', f, '/tmp/ip/r'], capture_output=True, text=True).stdout); i = Image.open('/tmp/ip/r-1.pnm')
    elif ad == 'pdf': i = __import__('pypdfium2').PdfDocument(f)[0].render(scale=0.6).to_pil()
    else: i = Image.open(f)
    print('BOYUT', ad, i.size); i = i.convert('RGB'); i.thumbnail((400, 500)); b = io.BytesIO(); i.save(b, 'JPEG', quality=70); print('IMG', 'cikti' + ad, base64.b64encode(b.getvalue()).decode())
