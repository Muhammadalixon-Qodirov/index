# INDEX hisoblash metodologiyasi

Hisoblash yadrosi: [`core/internal/engine`](../core/internal/engine). Asos — oraliq hisobot
(AL-9124104362), 2.2–2.3-paragraflar. Har bir qoida nazorat testi bilan qo'riqlanadi
([`engine_test.go`](../core/internal/engine/engine_test.go)).

## Versiyalar

| Versiya | Panel | P5/P95 | To'ldirilgan ulush chegarasi | Maqsad |
|---|---|---|---|---|
| **1.0** | faqat hisobotga kirgan kuzatuvlar | tasdiqlangan (hisobotdagi) | cheklanmaydi | Hisobotni aynan qayta hosil qilish |
| **1.1** | to'liq panel (hududlar SOATO bo'yicha tiklangan) | paneldan hisoblanadi | 10% (TT talabi) | TT ga to'liq mos hisob |

| **1.2** | 1.1 dagidek, mutlaq sonlar 10 000 aholiga | paneldan hisoblanadi | 10% | Hudud kattaligining bevosita ta'sirini olib tashlash (loyiha, metodolog tasdig'i kutiladi) |
| **1.3** | 1.1 dagidek, **2010–2025** | paneldan hisoblanadi | 10% | Eng yangi ma'lumot. Saytda shu versiya ko'rinadi |

Versiya parametrlari `ref.methodology_version` jadvalida. Joriy versiyani administrator tanlaydi.

## 1.3: 2025-yil

1.0 hisobotni takrorlaydi va 2024-yilda to'xtaydi. 1.3 shu formulalarni SIAT dagi eng yangi qiymatlar
ustida 2025-yilgacha davom ettiradi. 164 faol indikatordan 154 tasi hisobga kiradi, 10 tasi to'ldirilgan ulush 10% dan
oshgani uchun chiqariladi.

- 2025-yil qiymati 164 faol indikatordan 154 tasida 14 hududning hammasi bo'yicha bor. Qolganlari 2024-yil
  bilan to'ldiriladi va natijada `imputed` deb belgilanadi.
- Oxirgi yilda **hamma** hududga nol yozilgan, oldingi yilda esa qiymati bo'lgan qator hali kiritilmagan
  deb hisoblanadi (`engine.BlankUnreported`). 2025-yilda bular kollejlar bo'yicha 4 ta indikator.
- 2010–2024 natijalari 1.0 dan biroz farq qiladi: SIAT eski yillarni qayta hisoblagan, hududlar SOATO bo'yicha
  tiklangan va P5/P95 butun panelga tayanadi. Shuning uchun yillarni bitta versiya ichida solishtirish kerak.
- 2025-yilda "Raqamli infratuzilma" bali keskin pasaygan: tugatilgan korxonalar soni (RI-004) har bir hududda
  2–7 barobar oshgan. Qiymat rasmiy, o'zgartirilmagan.

Joriy versiyani tanlash: `indexd use -methodology 1.3` (rasmiy natijasi e'lon qilingan bo'lishi shart).

## 1.2: aholi jon boshiga

1.0 va 1.1 da reyting aholi soni reytingiga 0,91 darajada o'xshaydi: ko'p indikatorlar mutlaq sonda
(o'qituvchilar, muassasalar, bandlar soni), shuning uchun katta hudud ko'p ball oladi. 1.2 da 96 ta
mutlaq sonli faol indikator (`data/absolute_indicators.csv`, `ref.indicator.absolute`) 2-bosqichdan
oldin shu yilgi doimiy aholining (UJ-002) har 10 000 kishisiga keltiriladi. Qolgan qadamlar o'zgarmaydi.

Bo'linmaydi: nisbat va koeffitsiyentlar, aholi punktlari soni va qo'riqxonalar maydoni (aholiga emas,
hududga bog'liq). Aholi sonining o'zi (UJ-002, HI-018) bo'lingach o'zgarmas bo'ladi va neytral 50 ball oladi.

| 2024 | 1.0 | 1.1 | 1.2 |
|---|---|---|---|
| ITI | 69,84 | 71,07 | 84,06 |
| Aholi soni bilan Spearman | 0,91 | 0,91 | −0,56 |
| Kambag'allik darajasi bilan | 0,51 | 0,51 | 0,17 |
| Mahrumlik yaqinlashmasi bilan | −0,24 | −0,20 | 0,42 |

Cheklovlari:
- bog'lanish yo'qolmadi, o'rtacha darajada teskari bo'ldi: kichik hududlarda aholi boshiga muassasa ko'proq;
- K1–K4 chegaralari 1.0 taqsimotidan olingan: 1.2 da K1 bo'sh. 1.2 uchun alohida chegara kerak;
- ayrim juftliklar bir narsani o'lchaydigan bo'lib qoladi (masalan, KM-004 va KM-003, AS-028 va AS-029);
- reyting RI yoki HI yo'nalishi chiqarilsa ko'proq o'zgaradi (Spearman 0,86–0,87).

## 10 bosqich

| # | Bosqich | Qoida |
|---|---|---|
| 1 | Tekshiruv | Tuzilma tekshiriladi. Ochiq `critical` validatsiya muammosi bo'lsa, sikl boshlanmaydi. Kirish SHA-256 bilan muhrlanadi |
| 2 | Bo'shliqlarni to'ldirish | Har bir hudud qatorida ichki bo'shliq chiziqli interpolyatsiya, chetdagisi eng yaqin kuzatuv bilan to'ldiriladi. Kuzatuvi yo'q qator bo'sh qoladi. To'ldirilgan ulush chegaradan oshsa, indikator chiqariladi |
| 3 | Chegara qiymatlari | P5 va P95 — butun panel (hudud × yil) bo'yicha chiziqli persentil. Tasdiqlangan chegara bo'lsa, o'shanisi olinadi |
| 4 | Normallashtirish | X ∈ [P5, P95] gacha kesiladi. **P:** (X−P5)/(P95−P5)·100. **N:** (P95−X)/(P95−P5)·100. **U:** (1−\|X−opt\|/Δ)·100, Δ = max(P95−opt, opt−P5). P5 = P95 bo'lsa, barcha kataklar 50 ball oladi |
| 5 | Yo'nalish bali | Indikator ballarining arifmetik o'rtachasi (mavjudlari bo'yicha) |
| 6 | HITHI | Mavjud yo'nalish ballarining geometrik o'rtachasi; har bir ball ε = 0,1 dan past olinmaydi |
| 7 | Reyting, klaster, trend | Reyting — har yil bo'yicha (1 — eng yuqori). Klasterlar: K1 ≥ 54,13 > K2 ≥ 49,06 > K3 ≥ 43,51 > K4. Trend — HITHI ning o'rtacha yillik o'sish sur'ati (CAGR) bo'yicha |
| 8 | ITI | 14 hudud HITHI qiymatlari bo'yicha: Gini, Theil L, CV (n−1), aholi vaznli Williamson. Har biri (1 − C/Cmax)·100 ga keltiriladi (Cmax: 0,30 / 0,15 / 33 / 0,30), so'ng o'rtacha olinadi |
| 9 | Konvergensiya | σ: har yilgi SD va CV, CV ning chiziqli qiyaligi. β: boshlang'ich yil ln(x₀) ~ o'rtacha yillik log-o'sish regressiyasi; β < 0 bo'lsa, λ va yarim yemirilish davri |
| 10 | Strategik kompas | w = base · κ(klaster) · τ(trend) / Z — 14 hudud × 12 yo'nalish × 4 vosita |

ITI darajalari: ≥ 75 juda past tengsizlik, 60–75 past, 45–60 o'rta, 30–45 yuqori, < 30 kritik.

## Oraliq hisobot bilan solishtirish

`indexd verify` buyrug'i bazasiz ishlaydi (`data/` paketidan). Natija:

| Ko'rsatkich | Maks. farq | Izoh |
|---|---|---|
| P5/P95 (164 × 2) | 0 | aniq |
| 12 yo'nalish bali (14 × 15) | < 3·10⁻¹⁴ | suzuvchi nuqta darajasida |
| HITHI (14 × 15) | < 7·10⁻¹⁴ | |
| Gini, Theil L, CV | < 2·10⁻¹⁴ | |
| Williamson | 0,0008 | quyida |
| ITI | 0,066 | Williamson orqali |

**Williamson vaznlari.** Hisobotda aholi soni qaysi yil bo'yicha olingani ko'rsatilmagan.
Hech bir yilning aholisi uni aniq qayta hosil qilmaydi. INDEX barcha yillar uchun 2024-yil
aholisini oladi: farq ≤ 0,0008, ITI ga ta'siri ≤ 0,07 punkt.

## Hisobotdan farq qiluvchi yoki aniqlashtirilgan joylar

1. **Trend (T+/T−).** CAGR > 0 qoidasi bo'yicha 2010–2024-yillarda barcha 14 hudud T+ chiqadi.
   Hisobotda Qoraqalpog'iston, Navoiy va Xorazm T− deb berilgan. Bu hech qaysi o'sish
   o'lchovi yoki davr oynasidan kelib chiqmaydi: hisobot T− ni sifat omillari bilan asoslaydi
   (Orol inqirozi, suv taqchilligi, qishloq xo'jaligi). INDEX trendni qoida bo'yicha hisoblaydi,
   ekspert tuzatishlarini esa asosi bilan `cfg.trend_override` da alohida saqlaydi. Har bir
   natijada ikkala qiymat (`computed_trend`, `trend`) va tuzatish sababi ko'rsatiladi.

2. **Konvergensiya.** Hisobot matnida "HITHI standart og'ishi 11,2 dan 9,4 gacha kamaydi"
   deyilgan. Hisobot ma'lumotlari bo'yicha esa SD 5,70 → 7,40 ga, CV 14,2% → 15,2% ga o'sgan
   (σ-divergensiya), β = +0,004 (β-konvergensiya yo'q). K4 klasterining o'rtacha yillik o'sishi
   +1,47 emas, +0,38 punkt. INDEX ma'lumotdan hisoblangan qiymatlarni ko'rsatadi.

3. **K3 klasterining κ koeffitsiyenti.** Manba jadvalida bitta katak tushib qolgan; tiklangan
   qiymat va asosi — `data/strategy/compass_v1.json` → `kappa_notes`.

4. **Hududlar nomi.** 63 ta manba varag'ida qisqa nomlar hisobotda hududga bog'lanmagan
   (`data/README.md`). 1.0 buni aynan takrorlaydi, 1.1 tuzatadi.

## Determinizm

Bir xil kirish bit-ma-bit bir xil natija beradi:
- saralash barqaror;
- xaritalar xeshda kalit bo'yicha tartiblangan;
- barcha NaN bir xil yoziladi.

Kirish xeshi (`calc.run.input_hash`) natija bilan saqlanadi. Har kim e'lon qilingan natijani
shu kirishdan qayta hosil qilib tekshira oladi.

## Unumdorlik

To'liq sikl (14 hudud × 15 yil × 164 indikator) yadroda ≈ 9 ms bajariladi; baza bilan,
natijalarni yozish bilan birga — < 1 s. TT chegarasi 10 daqiqa.
