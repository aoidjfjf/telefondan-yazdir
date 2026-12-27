// Arayüzün beklediği window.Yerel; cevap gerekenler burada, işin kendisi Swift tarafında.
(() => {
  const g = (...a) => webkit.messageHandlers.yerel.postMessage(a);
  let es = ESLESIK;
  const Y = { ios: true, eslesik: () => es, coz() { es = false; g('coz') },
    esles(t) { const ok = /^http:\/\/(?:\d{1,3}\.){3}\d{1,3}:\d{1,5}\/#[a-z0-9]{8}\.[a-z0-9]{26}$/.test(t); if (ok) { es = true; g('esles', t) } return ok } };
  for (const a of ['hazir', 'basla', 'ekle', 'gonder', 'wBasla', 'wBitir', 'wGonder', 'hBasla', 'hBitir', 'web', 'tara', 'qr']) Y[a] = (...v) => g(a, ...v);
  window.Yerel = Y;
})();
