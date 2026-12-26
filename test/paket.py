import json, struct, sys, time
b = open(sys.argv[1], 'rb').read()
h = json.dumps({'id': 'paket%d' % time.time(), 'zaman': int(time.time() * 1000), 'ad': 'foto', 'kopya': 1, 'sb': False,
                'parcalar': [{'yatay': False, 'resimler': [{'boyut': len(b), 'x': 20, 'y': 30, 'w': 100, 'h': 150}]}]}).encode()
open(sys.argv[2], 'wb').write(struct.pack('>I', len(h)) + h + b)
