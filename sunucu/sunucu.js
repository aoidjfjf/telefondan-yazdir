// Telefondan Yazdır aktarma sunucusu (Cloudflare Workers + Durable Objects, ücretsiz pakette çalışır).
// Telefon şifreli parçaları kanala bırakır, bilgisayar bekleyen WebSocket'ten haber alıp indirir. Sunucu anahtarı bilmez.
// Uçlar ntfy'ın küçük bir alt kümesidir: PUT /kanal, GET /kanal/json, GET /kanal/file/no; ek olarak /ws ve /durum.
import { DurableObject } from 'cloudflare:workers';

const YOL = /^\/(yz[0-9a-f]{40})(?:\/(json|ws|durum|file)(?:\/(\d{1,15}))?)?$/;
const OMUR = 3 * 3600e3, PARCA = 2_000_000, YAZI = 4096, KANAL = 80_000_000;
const ORTAK = { 'Access-Control-Allow-Origin': '*', 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff' };
const json = (v, status = 200) => Response.json(v, { status, headers: ORTAK });
const hata = (kod, m) => json({ hata: m }, kod);

export default {
  async fetch(r, env) {
    const u = new URL(r.url), m = YOL.exec(u.pathname);
    if (!m) return u.pathname === '/' ? new Response('Telefondan Yazdır aktarma sunucusu', { headers: { 'Content-Type': 'text/plain; charset=utf-8' } }) : hata(404, 'yok');
    if (r.method === 'OPTIONS') return new Response(null, { status: 204, headers: { ...ORTAK, 'Access-Control-Allow-Methods': 'GET, PUT, POST', 'Access-Control-Allow-Headers': 'Filename, X-Firebase, Content-Type', 'Access-Control-Max-Age': '86400' } });
    if (env.SINIR && !(await env.SINIR.limit({ key: r.headers.get('CF-Connecting-IP') || '-' })).success) return hata(429, 'çok sık');
    return env.ODA.get(env.ODA.idFromName(m[1])).fetch(r);
  },
};

export class Oda extends DurableObject {
  dinleyen = new Set();

  constructor(ctx, env) {
    super(ctx, env);
    this.sql = ctx.storage.sql;
    ctx.blockConcurrencyWhile(async () => {
      this.sql.exec('CREATE TABLE IF NOT EXISTS mesaj(no INTEGER PRIMARY KEY AUTOINCREMENT, zaman INTEGER, ad TEXT, metin TEXT, boyut INTEGER, veri BLOB)');
    });
  }

  async fetch(r) {
    const u = new URL(r.url), [, kanal, ne, no] = YOL.exec(u.pathname), kok = u.origin + '/' + kanal;
    if (r.method === 'PUT' || r.method === 'POST') return ne ? hata(405, 'olmaz') : this.al(r, kok);
    if (r.method !== 'GET') return hata(405, 'olmaz');
    if (ne === 'file') {
      const s = no && this.sql.exec('SELECT veri FROM mesaj WHERE no=? AND ad IS NOT NULL', +no).toArray()[0];
      return s ? new Response(s.veri, { headers: { ...ORTAK, 'Content-Type': 'application/octet-stream' } }) : hata(404, 'yok');
    }
    if (ne === 'durum') return json({ acik: this.ctx.getWebSockets().length > 0, gordu: (await this.ctx.storage.get('gordu')) || 0 });
    const eski = this.eskiler(u.searchParams.get('since') || '', kok);
    if (ne === 'ws') {
      if (r.headers.get('Upgrade')?.toLowerCase() !== 'websocket') return hata(426, 'websocket gerekir');
      const acik = this.ctx.getWebSockets();
      if (acik.length >= 5) acik[0].close(1000, 'yeni bağlantı');
      const [a, b] = Object.values(new WebSocketPair());
      this.ctx.acceptWebSocket(b);
      await this.ctx.storage.put('gordu', Date.now());
      for (const s of eski) b.send(s);
      return new Response(null, { status: 101, webSocket: a });
    }
    return ne === 'json' ? this.akis(eski) : hata(404, 'yok');
  }

  satir(m, kok) {
    return JSON.stringify({ id: String(m.no), time: Math.floor(m.zaman / 1000), event: 'message', message: m.metin || '',
      ...(m.ad ? { attachment: { name: m.ad, size: m.boyut, url: `${kok}/file/${m.no}` } } : {}) });
  }

  // since: "10m", "3h" ya da son görülen mesajın numarası
  eskiler(s, kok) {
    const d = /^(\d{1,4})([smh])$/.exec(s), taban = Date.now() - (d ? Math.min(OMUR, d[1] * { s: 1e3, m: 6e4, h: 36e5 }[d[2]]) : OMUR);
    return this.sql.exec('SELECT no,zaman,ad,metin,boyut FROM mesaj WHERE zaman>=? AND no>? ORDER BY no', taban, d ? 0 : +s || 0).toArray().map(m => this.satir(m, kok));
  }

  async al(r, kok) {
    const ad = r.headers.get('Filename'), sinir = ad ? PARCA : YAZI;
    if (ad && !/^[\w.-]{1,80}$/.test(ad)) return hata(400, 'dosya adı');
    if (+r.headers.get('Content-Length') > sinir) return hata(413, 'büyük');
    const veri = await r.arrayBuffer();
    if (!veri.byteLength || veri.byteLength > sinir) return hata(413, 'boyut');
    if (this.sql.exec('SELECT coalesce(sum(boyut),0) t FROM mesaj').one().t + veri.byteLength > KANAL) return hata(413, 'kanal dolu');
    const zaman = Date.now(), metin = ad ? null : new TextDecoder().decode(veri);
    const { no } = this.sql.exec('INSERT INTO mesaj(zaman,ad,metin,boyut,veri) VALUES(?,?,?,?,?) RETURNING no', zaman, ad, metin, veri.byteLength, ad ? veri : null).one();
    if ((await this.ctx.storage.getAlarm()) === null) await this.ctx.storage.setAlarm(zaman + OMUR);
    const s = this.satir({ no, zaman, ad, metin, boyut: veri.byteLength }, kok);
    for (const w of this.ctx.getWebSockets()) try { w.send(s); } catch { }
    for (const f of this.dinleyen) f(s);
    return new Response(s + '\n', { headers: { ...ORTAK, 'Content-Type': 'application/json' } });
  }

  // Telefon cevabı buradan bekler; bağlantı en çok 8 dakika açık kalır.
  akis(eski) {
    const { readable, writable } = new TransformStream(), y = writable.getWriter(), kod = new TextEncoder();
    let bitti = false;
    const kapat = () => { if (bitti) return; bitti = true; clearInterval(canli); clearTimeout(son); this.dinleyen.delete(yolla); y.close().catch(() => { }); };
    const yolla = s => { y.write(kod.encode(s + '\n')).catch(kapat); };
    const canli = setInterval(() => yolla('{"event":"keepalive"}'), 30e3), son = setTimeout(kapat, 480e3);
    this.dinleyen.add(yolla);
    yolla('{"event":"open"}');
    eski.forEach(yolla);
    return new Response(readable, { headers: { ...ORTAK, 'Content-Type': 'application/x-ndjson' } });
  }

  // Bilgisayar işi aldıktan sonra parçaları sildirir: "sil 3 4 5"
  webSocketMessage(w, m) {
    const l = typeof m === 'string' && m.length < 1000 && /^sil((?: \d{1,15})+)$/.exec(m);
    if (l) for (const no of l[1].trim().split(' ')) this.sql.exec('DELETE FROM mesaj WHERE no=?', +no);
  }
  webSocketClose(w) { try { w.close(); } catch { } }
  webSocketError() { }

  async alarm() {
    this.sql.exec('DELETE FROM mesaj WHERE zaman<=?', Date.now() - OMUR);
    const { z } = this.sql.exec('SELECT min(zaman) z FROM mesaj').one();
    if (z) await this.ctx.storage.setAlarm(z + OMUR);
  }
}
