# Deneme belgeleri: belge.py klasör
import sys, docx, openpyxl
from docx.shared import Cm, Pt
k = sys.argv[1]
d = docx.Document(); s = d.sections[0]; s.page_width, s.page_height = Cm(21), Cm(29.7); s.left_margin = s.right_margin = Cm(2.5)
d.add_heading('Kira Sözleşmesi', 0)
p = d.add_paragraph('Bu sözleşme şu şartlarla '); p.add_run('kalın').bold = True; p.add_run(' ve '); p.add_run('eğik').italic = True; p.add_run(' yazıyla düzenlenmiştir. Ğ ğ İ ı Ş ş Ç ç Ö ö Ü ü')
t = d.add_table(rows=1, cols=3); t.style = 'Table Grid'
for c, x in zip(t.rows[0].cells, ('Ürün', 'Adet', 'Fiyat')): c.text = x
for i in range(4):
    for c, x in zip(t.add_row().cells, (f'Kalem {i + 1}', str(i + 1), f'{(i + 1) * 12},50 TL')): c.text = x
for i in range(22): d.add_paragraph(f'Madde {i + 1}: ' + 'Taraflar bu maddeyi okuyup kabul etmiştir. ' * 5)
d.add_page_break(); d.add_heading('Ek 1', 1); d.add_paragraph('Son sayfa'); d.save(k + '/Sözleşme.docx')
b = openpyxl.Workbook(); w = b.active; w.title = 'Satışlar'; w.append(['Tarih', 'Müşteri', 'Tutar'])
for i in range(70): w.append([f'{i % 28 + 1:02}.12.2026', f'Müşteri <{i + 1}>', (i + 1) * 99.5])
g = b.create_sheet('Geniş'); g.append([f'Sütun {i + 1}' for i in range(14)]); g.append(list(range(14))); b.save(k + '/Satış.xlsx')
open(k + '/liste.csv', 'wb').write('Ürün;Adet\nÇay;3\nŞeker;5\n'.encode('cp1254'))
open(k + '/not.txt', 'w').write('Alışveriş\n- Süt\n- Ekmek <2 adet>\n' * 3)
