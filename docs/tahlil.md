# Tahlil modellari

`analytics/` rasmiy hisob natijalarini (`calc`) faqat o'qiydi va xulosalarini alohida `ml` sxemasiga
yozadi. Prognoz va ssenariy indeks hisobiga kirmaydi. Bir xil kirish doim bir xil natija beradi; har
bir tahlil kod versiyasi va kirish xeshi bilan saqlanadi.

```sh
make analytics-setup          # bir marta
make analyze                  # rasmiy va oxirgi sikllar, so'ng tumanlar
make analyze ARGS="--run 5"   # bitta sikl
make analyze ARGS="--watch"   # hisob sikli tugashini kutib, darrov tahlil qilish
```

Server xizmati `--watch` bilan ishlaydi: hisob sikli yakunlanganda yadro PostgreSQL `NOTIFY` yuboradi va
tahlil yarim daqiqacha vaqtda tayyor bo'ladi. Shu oraliqda prognoz va xavf zonalari sahifasi «tahlil tayyorlanmoqda» deb turadi.

Quyidagi raqamlar e'lon qilingan 1.0 sikli uchun, boshqasi aytilmagan bo'lsa.

## Prognoz

HITHI (14 hudud), yo'nalish ballari va ITI uchun 3 yil oldinga, 80% va 95% oraliq bilan.

Nomzodlar: o'zgarmaydi (naive), o'rtacha o'sish (drift), chiziqli trend, so'nuvchi trendli Holt, ridge
regressiya, gradient boosting va uchtasining o'rtachasi. Har biri 2016-yildan boshlab orqaga qarab
sinaladi: model faqat o'sha yilgacha bo'lgan qiymatlarni ko'radi. G'olib 2020-yilgacha bo'lgan nishonlarda
tanlanadi, sifati 2021–2024-yillarda o'lchanadi. Murakkab model naive dan kamida 5% yaxshi bo'lmasa,
naive ishlatiladi.

| Nishon | Tanlangan model | 1 yillik xato (MAE), 2021–2024 | 3 yillik xato | Naive ga nisbatan |
|---|---|---|---|---|
| HITHI | drift | 1,20 ball | 1,48 ball | 8–24% yaxshi |
| Yo'nalishlar | naive | 3,39 ball | 4,84 ball | — |
| ITI | naive | 2,05 ball | 2,08 ball | — |

- Mashinali o'qitish yo'nalishlarda yetarli ustunlik bermadi: 15 yillik qator buning uchun qisqa.
- 1.1 siklida HITHI uchun ham drift tanlandi, lekin sinov davrida naive dan farqi −3…+3%.
- ITI bitta qator bo'lgani uchun uning sinovi 2–4 nuqtaga tayanadi: oraliq taxminiy.
- Ballar butun davr P5/P95 chegaralari bilan hisoblangan, shuning uchun sinov xatosi haqiqiydan biroz
  kichik bo'lishi mumkin.

## Anomaliyalar

Kutilgan qiymat = o'tgan yilgi qiymat + shu yilda barcha hududlarga xos (mediana) o'zgarish. Og'ish
hudud va indikatorning odatdagi tebranishidan 8 marta katta bo'lsa, belgilanadi:

- `spike` — bir yillik cho'qqi, keyin qaytgan (ko'pincha kiritish xatosi);
- `shift` — sakrash va shu darajada qolish;
- `break` — barcha hududlar birdan siljigan (uslub, birlik yoki soxta nol).

Sifat sun'iy xato kiritib o'lchanadi: 10 marta xato 96%, 2 marta xato 66% hollarda topiladi; kataklarning
0,3% i belgilanadi. Qiymat o'zgartirilmaydi, qaror operatorniki.

## Klasterlar izohi

K1–K4 chegaralari metodologiyada qotirilgan; modul faqat izohlaydi: chegaragacha masofa (odatdagi yillik
o'zgarishdan kichik bo'lsa — «chegarada»), kuchli va zaif yo'nalishlar, eng o'xshash hududlar.
Toifalar daraja bo'yicha ajratilgan: yo'nalishlar tuzilishi bo'yicha tabiiy guruhlarga deyarli mos
kelmaydi (siluet 0,01). Interfeysda ular «tur» emas, nisbiy o'rin deb ko'rsatiladi.

## Sezgirlik

Asosiy HITHI 2024 reytingi bilan Spearman korrelyatsiyasi:

| Usul | 1.0 | 1.1 |
|---|---|---|
| Arifmetik o'rtacha | 1,00 | 0,97 |
| PCA vaznlari | 1,00 | 0,99 |
| Bitta yo'nalishsiz (eng past) | 0,99 | 0,92 |
| Rasmiy kambag'allik darajasi (KM-001) | 0,51 | 0,51 |
| Ko'p o'lchovli mahrumlik (yaqinlashma) | −0,24 | −0,20 |
| **Aholi soni** | **0,91** | **0,91** |
| **Kattalikka bog'liq indikatorlar jon boshiga** | **0,42** | **−0,05** |

Reyting vazn va agregatsiya usuliga chidamli, lekin **hududning kattaligiga kuchli bog'liq**: 1.0 dagi
164 indikatordan 51 tasi (o'qituvchilar, muassasalar, bandlar soni va h.k.) mutlaq sonda va aholi soniga
deyarli mutanosib. Ular aholi soniga bo'linsa, reyting sezilarli o'zgaradi. Rasmiy hisob metodologiya
bo'yicha qoladi; qaror metodologniki. Jon boshiga hisoblaydigan loyiha versiyasi — 1.2
([`metodologiya.md`](metodologiya.md)).

Hududlar kesimida rasmiy ko'p o'lchovli kambag'allik indeksi e'lon qilinmagan. Uning o'rnida salomatlik,
ta'lim va turmush sharoitining olti ochiq ko'rsatkichidan tiklangan yaqinlashma ishlatiladi.

## Xavf zonalari

Uch belgi birga qaraladi: past natija (eng past chorak), salbiy tendensiya (5 yillik Teil–Sen qiyaligi)
va yuqori tarqoqlik (medianadan katta). Past natija majburiy: yolg'iz o'zi — `watch`, yana bittasi bilan —
`medium`, uchalasi — `high`. Har bir zona qaysi ko'rsatkichlarga asoslangani va «diagnostik natija, siyosiy
qarorni almashtirmaydi» izohi bilan qaytadi.

## Ssenariy

`POST /api/v1/scenario` siklni xotirada qayta hisoblaydi: indikator qiymati, bazaviy D-B-N-I ulushlari,
κ, τ, klaster va trend chegaralarini o'zgartirish mumkin. 1.2 da mutlaq sonli indikatorning `value` qiymati
10 000 aholiga beriladi; `percent` barcha versiyalarda bir xil ishlaydi. P5/P95 siklniki bo'lib qoladi, shuning uchun
farq faqat kiritilgan o'zgarishdan kelib chiqadi. Bazaga hech narsa yozilmaydi; javob va eksport
faylining har bir qatori «SSENARIY — RASMIY NATIJA EMAS» deb belgilanadi.

```json
{"indicators": [{"indicator": "AS-029", "region": 1724, "percent": 30}], "tau": {"T+": [1.5, 1, 1, 1]}}
```

## Tumanlar

206 tuman va shahar 15 ko'rsatkich bo'yicha solishtiriladi (indeks hisobiga kirmaydi). Har biri uchun turi
bir xil (tuman yoki shahar), aholisi, zichligi va shahar aholisi ulushi eng yaqin 10 tasi topiladi. Me'yor —
ularning medianasi; undan 10% dan ko'p yomon bo'lsa — `behind`.

Yetishmovchilik = (me'yor − qiymat) × aholi. Masalan, Ko'kdala tumanida (2025) 10 000 aholiga 5,6 shifokor,
o'xshash tumanlarda 14,7: farq 175 shifokor.

- Yirik shahar muassasalari qo'shni tumanlarga ham xizmat qiladi: raqam ehtiyojning yuqori chegarasi.
- Me'yor o'xshash tumanlarning amaldagi darajasi, qonuniy normativ emas.
- `reliable: false` — yaqin o'xshashi yo'q tuman (masalan, G'ozg'on, Tomdi).
- Go'daklar o'limi, investitsiya va yangi uy-joy yillik tebranishi katta bo'lgani uchun 3 yillik o'rtacha.
