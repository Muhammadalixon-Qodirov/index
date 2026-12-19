# INDEX ma'lumot paketi

Tizimning boshlang'ich (seed) ma'lumotlari. Bazaga `indexd seed` buyrug'i bilan yuklanadi.

| Fayl | Mazmuni |
|---|---|
| `regions.csv` | 14 hudud: SOATO kodi, ISO 3166-2, uz/ru/en nomlari, 2024-yil aholisi (ming kishi) |
| `directions.csv`, `pillars.csv` | HITHI ning 12 yo'nalishi va 4 ta tarkibiy guruhi |
| `indicators.csv` | 181 indikator reyestri: yo'nalish, birlik, yo'nalganlik (P/N/U), optimum, holat |
| `observations.csv` | Xom panel, uzun format: `indicator, region, year, value, in_report` |
| `reference/report_v1.json` | Oraliq hisobotning nazorat qiymatlari: P5/P95, yo'nalish ballari, HITHI, ITI, dispersiya |
| `strategy/compass_v1.json` | D-B-N-I bazaviy matritsasi, klaster (κ) va tendensiya (τ) koeffitsiyentlari |
| `geo/regions.geojson` | Hudud chegaralari (geoBoundaries UZB-ADM1, ODbL 1.0) |
| `sources.csv` | Tashqi ma'lumot manbalari va ularning ulanish rejimi |

## Qayta yig'ish

```sh
python tools/extract_research_panel.py --raw <xom.json> --results <natijalar.json> --out data
python tools/build_region_geometry.py --src <uzb-adm1.geojson> --regions data/regions.csv --out data/geo/regions.geojson
```

## Ma'lumot sifati bo'yicha topilmalar

**Hudud nomlarining nomuvofiqligi.** 63 ta manba varag'ida hududlar qisqa shaklda yozilgan
("Andijon", "Toshkent vil."). Oraliq hisobot hisobida bu yozuvlar hududga bog'lanmagan:
UJ, HI va EK yo'nalishlarida 13 hudud uchun indikator faqat Toshkent shahri qiymatiga ega
bo'lib qolgan va P5 = P95 qoidasi bo'yicha barcha hududlar neytral 50 ball olgan.

INDEX hududlarni SOATO kodi orqali normallashtiradi va 11 921 kuzatuvni tiklaydi
(`in_report = 0`). Natijada:

- metodologiya **1.0** (faqat `in_report = 1`) hisobot natijalarini aniq qayta hosil qiladi —
  bu hisoblash yadrosining regressiya testi;
- metodologiya **1.1** (to'liq panel) UJ, HI, EK yo'nalish ballarini 35–49 punktgacha,
  HITHI ni 18 punktgacha o'zgartiradi. 1.1 ni nashr etish metodolog tasdig'idan o'tadi.

**Doimiy indikatorlar.** Agar indikatorning P5 = P95 bo'lsa, u hududlarni farqlamaydi va
barcha hudud-yil kataklari 50 ball oladi (kuzatuv bo'lmagan kataklar ham).

**Chiqarilgan indikatorlar (17).** Nomi aniqlanmagan varaqlar (DM-012/013, KM-006..008),
faqat respublika qiymatiga ega bo'lganlar (EK-003..006) va to'liqlik mezonidan o'tmaganlar.
Sabablari `indicators.csv` ning `exclusion_reason` ustunida.

**Strategik kompas.** Manba jadvalida K3 klasterining bitta κ katagi tushib qolgan;
tiklangan qiymat `compass_v1.json` → `kappa_notes` da izohlangan.
