# INDEX ma'lumot paketi

Tizimning boshlang'ich (seed) ma'lumotlari. Bazaga `indexd seed` buyrug'i bilan yuklanadi.

| Fayl | Mazmuni |
|---|---|
| `regions.csv` | 14 hudud: SOATO kodi, ISO 3166-2, uz/ru/en nomlari, 2024-yil aholisi (ming kishi) |
| `directions.csv`, `pillars.csv` | HITHI ning 12 yo'nalishi va 4 ta tarkibiy guruhi |
| `indicators.csv` | 186 indikator reyestri (TT dagi 181 ta, 1.4 uchun 3 ta va kontekst uchun 2 ta): yo'nalish, birlik, yo'nalganlik (P/N/U), optimum, holat |
| `siat_bindings.csv` | Har bir indikatorning SIAT dagi rasmiy to'plami, uz/ru/en nomi, birligi va moslik dalili |
| `observations.csv` | Xom panel, uzun format: `indicator, region, year, value, in_report` |
| `siat_updates.csv` | SIAT dan keyin yuklangan 10 989 qiymat (2025-yil va qayta hisoblangan yillar): `indicator, region, year, value`. 1.0 bularni ishlatmaydi |
| `headline_indicators.csv` | Bosh sahifadagi 10 ko'rsatkich: nomi, birligi, ta'sirlangan aholini hisoblash usuli, SIAT to'plamlari |
| `headline_values.csv`, `headline_sources.csv` | Respublika qiymatlari, Jini va detsil koeffitsiyenti, 3–5 yoshli bolalar soni; yuklangan to'plamlarning sanasi va SHA-256 kodi |
| `methodology_changes.csv` | 1.4 qo'shgan va chiqargan indikatorlar, sababi bilan |
| `indicator_translations.csv` | Yangi indikatorlarning ruscha va inglizcha nomi |
| `reference/report_v1.json` | Oraliq hisobotning nazorat qiymatlari: P5/P95, yo'nalish ballari, HITHI, ITI, dispersiya |
| `strategy/compass_v1.json` | D-B-N-I bazaviy matritsasi, klaster (κ) va tendensiya (τ) koeffitsiyentlari |
| `geo/regions.geojson` | Hudud chegaralari (geoBoundaries UZB-ADM1, ODbL 1.0) |
| `geo/district_sources.csv` | 206 tuman va shaharning SOATO kodi qaysi manbadagi qaysi chegaraga mosligi (Kontur/OpenStreetMap, OCHA COD-AB, geoBoundaries). Tayyor xarita: `web/public/geo/districts.json` |
| `supplementary_indicators.csv`, `supplementary_observations.csv` | Indeksga kirmaydigan 22 ta qo'shimcha hududiy qator (tahlil va qiyos uchun) |
| `absolute_indicators.csv` | 96 ta mutlaq sonli indikator: 1.2 metodologiyasida 10 000 aholiga keltiriladi |
| `districts.csv`, `district_metrics.csv`, `district_context.csv`, `district_observations.csv` | 206 tuman va shahar, 15 ko'rsatkich, 2010–2025; indeksga kirmaydi. Hamma tumanda nol turgan yillar (kiritilmagan ma'lumot) olib tashlangan |
| `legal/documents/*.json` | lex.uz dan olingan 31 ta hujjat matni, bandlarining manzili bilan |
| `legal/executors.csv` | Hujjatlardagi ijrochilar reyestri: uz/ru/en nomi va yozilish shakllari |
| `legal/direction_keywords.csv` | Topshiriqni INDEX yo'nalishiga bog'laydigan kalit so'zlar |
| `sources.csv` | Tashqi ma'lumot manbalari va ularning ulanish rejimi |

## Qayta yig'ish

```sh
python tools/extract_research_panel.py --raw <xom.json> --results <natijalar.json> --out data
python tools/siat_bindings.py fetch   # ~2 500 to'plam, var/siat/ keshiga
python tools/siat_bindings.py match   # numpy kerak; indicators.csv dan keyin ishga tushiriladi
python tools/headline.py              # asosiy ko'rsatkichlar, respublika qiymatlari
python tools/supplementary.py         # qo'shimcha qatorlar
python tools/district_panel.py        # tumanlar paneli
python tools/build_region_geometry.py --src <uzb-adm1.geojson> --regions data/regions.csv --out data/geo/regions.geojson
python tools/build_district_geometry.py --osm <kontur_boundaries_UZ.gpkg> --ocha <uzb_admin2.geojson> --data data --out web/public/geo/districts.json   # shapely kerak
```

## Rasmiy manbaga bog'lash

Manba fayllarda 104 indikatorning SIAT raqami ko'rsatilmagan, 16 faol indikatorning (DM-001..011,
KM-001..005) xom panelda nomi ham yo'q edi. `tools/siat_bindings.py` katalogdagi hududiy yillik to'plamlarni
har bir indikator bilan qiymatlari bo'yicha solishtiradi. Qiymati bor 171 indikatorning hammasiga
to'plam topildi:

| `match` | Soni | Ma'nosi |
|---|---|---|
| `sheet` | 77 | raqam manba varag'ida ko'rsatilgan |
| `exact` | 62 | umumiy kataklarning kamida 95 foizi bir xil |
| `revised` | 18 | ayrim yillar to'liq mos, qolganlarini SIAT keyin qayta hisoblagan |
| `series` | 14 | nomi va hududlar tartibi mos, butun qator qayta hisoblangan; eng ehtiyotkor tekshiruvni talab qiladi |

Usul raqami ma'lum 77 indikatorda sinaldi: 72 tasida to'g'ri to'plam birinchi o'rinda chiqdi,
qolgan 5 tasi — SIAT qayta hisoblagan demografik qatorlar (AS-005, 007, 008, 010, 011).
Olti indikatorda to'plam nomi bo'yicha qo'lda tanlangan, sababi `REVIEWED` lug'atida yozilgan.
Bog'lanish tizimga taklif sifatida yoziladi, uni operator tasdiqlaydi.

**Nomi raqamiga mos kelmagan indikatorlar.** Oraliq hisobot jadvallarida DM-001..011 va KM-003..005
boshqa ko'rsatkich nomi bilan berilgan: KM-003 "Jini koeffitsienti (0–1)" deb yozilgan, chegaralari
esa 891–1397, ya'ni qiymatlar 10 000 aholiga pensiya va nafaqa oluvchilar soni. Paketda indikator
amaldagi qiymatlari bo'yicha nomlanadi. Yo'nalganlik hisobotdagidek qoldirilgan, shuning uchun DM-011,
KM-003 va KM-005 uchun u metodolog qarorini kutadi.

**Qayta hisoblangan qatorlar.** SIAT izohiga ko'ra, aholi va qishloq xo'jaligini ro'yxatga olish
natijalari bilan YaHM, sanoat va xizmatlar qatorlari 2017-yildan qayta hisoblangan. Panelda oldingi
qiymatlar turadi; yangilari `siat sync` bilan yuklanadi, hisobotdagi qiymat esa `baseline_value`
da saqlanadi. Yangi qiymatlar bilan 1.0 natijasi o'zgarmaydi (ITI 69,84), 1.1 da ITI 76,81 dan
71,07 ga tushadi (2026-yil dekabr holati).

## Qo'shimcha qatorlar

TT da indikatorlar soni 181 ta deb belgilangan, shuning uchun yangi qatorlar amaldagi indeksga qo'shilmagan va
bazaga yuklanmaydi. Ular indeksdagi bo'shliqlarni ko'rsatadi: MB da ishsizlik va bandlik darajasi, RI da
internet va mobil aloqa qamrovi yo'q. Ishsizlik darajasi, internet va mobil aloqa 1.4 loyihasiga kiritilgan.

**Gender portali.** gender.stat.uz katalogidagi 280 to'plamning 114 tasi yuklab tekshirildi, 79 tasida
hudud kesimi bor. Mos ko'rsatkichlarning aksariyati SIAT da ham mavjud va u yerda yangiroq: portaldagi
aholi soni qatori ro'yxatga olishdan oldingi qiymatlarda qolgan va panelning eski qiymatlari bilan bir
xil. Shu sababli asosiy manba — SIAT. Portaldan bitta qator olindi: boshqaruv xodimlari tarkibida
ayollar ulushi (839). SIAT dagi 3819 boshqa ko'rsatkich — korxona rahbarlari orasida ayollar ulushi.

## Ma'lumot sifati bo'yicha topilmalar

**Ma'lumot yo'qligi nol deb yozilgan.** SIAT ning o'zida ham nol: AM-012 (2014–2018), AS-032 va
AS-034 (2023–2024), AS-033 (2023), IS-004..007 (2010–2016), TI-004 (2010–2011), TI-012 (2013–2016).
XJ-002 (2023–2025) da esa nol faqat panelda, SIAT da haqiqiy qiymat bor.

**SIAT dagi shubhali qator.** DM-008 (to'plam 1178) da 2017 va 2018-yil qiymatlari 14 hududning
hammasida bir xil. UJ-012..015 da 2019-yildan qator uzilgan: UJ-014 medianasi 12 marta oshgan.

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
