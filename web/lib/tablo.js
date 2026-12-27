// Excel/CSV dosyasını ayrı iş parçacığında okuyup düz HTML tabloya çevirir; bozuk dosya uygulamayı etkileyemez.
importScripts('xlsx.core.min.js');
const kac = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
onmessage = e => {
  try {
    const k = XLSX.read(e.data.veri, { type: e.data.metin ? 'string' : 'array', cellFormula: false, cellHTML: false }), out = [];
    for (const ad of k.SheetNames) {
      const s = k.Sheets[ad], r = s['!ref'] && XLSX.utils.decode_range(s['!ref']);
      if (!r) continue;
      let hucre = 0, satirlar = [], sonS = 0, sonC = 0;
      for (let y = r.s.r; y <= r.e.r && hucre < 60000; y++) {
        const st = [];
        for (let x = r.s.c; x <= Math.min(r.e.c, r.s.c + 60); x++, hucre++) {
          const c = s[XLSX.utils.encode_cell({ r: y, c: x })], t = c ? (c.w ?? c.v ?? '') : '';
          if (t !== '') { sonS = y - r.s.r + 1; sonC = Math.max(sonC, st.length + 1); }
          st.push([t, c && c.t === 'n']);
        }
        satirlar.push(st);
      }
      if (!sonS) continue;
      out.push({ ad, sutun: sonC, html: (e.data.metin ? '' : '<h2>' + kac(ad) + '</h2>') + '<table>' + satirlar.slice(0, sonS).map(st => '<tr>' + st.slice(0, sonC).map(([t, n]) => `<td${n ? ' class="n"' : ''}>${kac(t)}</td>`).join('') + '</tr>').join('') + '</table>' });
    }
    postMessage({ sayfalar: out });
  } catch (h) { postMessage({ hata: String(h) }); }
};
