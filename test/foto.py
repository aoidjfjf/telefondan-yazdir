# Deneme ve mağaza görselleri için telifsiz, çizilmiş bir manzara üretir.  foto.py çıktı.jpg
import math, random, sys
from PIL import Image, ImageDraw, ImageFilter
random.seed(4); W, H = 1800, 2400
im = Image.new('RGB', (1, H))
for y in range(H):
    t = min(1, y / 1500); im.putpixel((0, y), tuple(int(a + (b - a) * t) for a, b in zip((44, 92, 150), (255, 206, 158))))
im = im.resize((W, H)); d = ImageDraw.Draw(im)
g = Image.new('RGB', (W, H)); ImageDraw.Draw(g).ellipse((1040, 760, 1440, 1160), fill=(120, 90, 50))
from PIL import ImageChops
im = ImageChops.add(im, g.filter(ImageFilter.GaussianBlur(120))); d = ImageDraw.Draw(im); d.ellipse((1140, 860, 1340, 1060), fill=(255, 241, 214))
def dag(taban, yuk, renk, tohum, s):
    f = [(random.Random(tohum + i).uniform(0, 6.28), (i + 1) ** 1.25, 1 / (i + 1) ** s) for i in range(9)]
    d.polygon([(0, H)] + [(x, taban - yuk * sum(a * math.sin(p + x / W * 3.2 * k) for p, k, a in f)) for x in range(0, W + 6, 6)] + [(W, H)], fill=renk)
dag(1290, 130, (143, 134, 160), 1, 1.1); dag(1450, 120, (92, 104, 135), 7, 1.1); dag(1620, 90, (52, 80, 104), 15, 1.2)
d.rectangle((0, 1740, W, H), fill=(70, 112, 134))
for i in range(260):
    y = random.randint(1745, H); w = random.randint(40, 260) * (1 + (y - 1740) / 700); x = random.gauss(1240, 90 + (y - 1740) * .7) if i % 2 else random.randint(0, W)
    d.rounded_rectangle((x - w / 2, y, x + w / 2, y + 5 + (y - 1740) / 110), 6, fill=(250, 214, 172) if i % 2 else (88, 131, 150))
d.polygon([(0, H), (0, 1980), (260, 2020), (620, 2170), (900, H)], fill=(24, 44, 52))
for x, y, s in ((90, 2010, 1.25), (250, 2050, .95), (400, 2110, 1.1), (560, 2180, .8)):
    d.rectangle((x - 9 * s, y - 60 * s, x + 9 * s, y + 40), fill=(20, 34, 40))
    for k in range(6): d.polygon([(x, y - (640 - k * 80) * s), (x - (52 + k * 22) * s, y - (470 - k * 84) * s), (x + (52 + k * 22) * s, y - (470 - k * 84) * s)], fill=(20, 38, 44))
im.save(sys.argv[1], quality=90)
