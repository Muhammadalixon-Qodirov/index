# Ma'lumot yig'ish va sifat nazorati

Har bir qiymat — qo'lda kiritilgan yoki SIAT dan kelgan — bazaga yozilishidan oldin bir xil
qoidalardan o'tadi. Qoidalar `core/internal/quality` paketida, bazaga bog'liq emas.

## Qoidalar

| Kod | Qoida | Daraja | Mazmuni |
|---|---|---|---|
| VR-01 | Hudud kodi | xato | Hudud SOATO kodi reyestrda bo'lishi kerak; noma'lum kodli qator yozilmaydi |
| VR-02 | Yil oralig'i | xato | Yil 1990 dan joriy yilgacha bo'lishi kerak; aks holda qator yozilmaydi |
| VR-03 | Takroriy yozuv | **kritik** | Bir hudud va yil uchun bir-biriga zid ikki qiymat berilgan; ikkalasi ham yozilmaydi |
| VR-04 | Son formati | xato | Qiymat chekli son bo'lishi kerak; aks holda qator yozilmaydi |
| VR-05 | Manfiy qiymat | **kritik** | Indikatorlar manfiy bo'la olmaydi; qiymat karantinga tushadi |
| VR-06 | Birlik oralig'i | **kritik** | Foiz 0–100, promille 0–1000 oralig'ida bo'lishi kerak; qiymat karantinga tushadi |
| VR-07 | Keskin sakrash | ogohlantirish | Hudud qiymati oldingi yilga nisbatan boshqa hududlardan 3 martadan ko'p farqli o'zgargan |
| VR-08 | Yakka cho'qqi | xato | Qiymat o'zaro yaqin ikki qo'shni yildan 3 martadan ko'p farq qiladi |
| VR-09 | Butun son | ogohlantirish | Sanoq birligidagi (kishi, birlik) qiymat kasr bo'lmasligi kerak |
| VR-10 | Hududlar qamrovi | xato | Yil uchun 14 hududning hammasida qiymat bo'lishi kerak |
| VR-11 | Bir xil qiymat | xato | Barcha hududda bir xil qiymat: respublika qiymati ko'chirilgan yoki ma'lumot o'rniga nol yozilgan |
| VR-12 | To'liqlik | ogohlantirish | Tahlil davrida yetishmayotgan qiymatlar ulushi 10% dan oshmasligi kerak (ISO/IEC 25012) |
| VR-13 | Masshtab siljishi | **kritik** | Barcha hududlar medianasi bir yilda 90 martadan ko'p siljigan (birlik almashgan); 5 martadan ko'pi — xato darajasida |
| VR-14 | Qayta ko'rib chiqish | ogohlantirish | Manba ilgari e'lon qilgan qiymatni 5% dan ko'p o'zgartirgan; hisobotdagi qiymat muzlatib saqlanadi |
| VR-15 | Hududiy farq | ogohlantirish | Yo'nalish bali bo'yicha hududlararo variatsiya koeffitsiyenti 2% dan past |
| VR-16 | Respublika jami | ogohlantirish | 14 hudud yig'indisi manbadagi respublika qiymatidan 1% dan ko'p farq qiladi |

- **Kritik** topilmada qiymat **karantinga** tushadi: bazaga yozilmaydi, muammo ochiladi va u
  yopilmaguncha hisob sikli ishga tushmaydi (1-bosqichda to'xtaydi).
- Xato va ogohlantirish hisobni to'xtatmaydi, lekin operator izoh bilan yopmaguncha ochiq turadi.
- Yopilgan muammo qiymat o'zgarmaguncha qayta ochilmaydi.
- Chegaralar mavjud panelda sozlangan: boshlang'ich ma'lumotda kritik topilma yo'q. Qoidalar
  o'zgartirilsa, buni `TestSeedPanelHasNoCriticalIssues` testi tekshiradi.

Muammoni yopish: karantin uchun `accept` (yozish) yoki `reject` (yozmaslik), boshqalari uchun
`dismiss`. Izoh majburiy, amal audit jurnaliga tushadi. Karantindan keyin katakka yangi qiymat
yozilgan bo'lsa, `accept` rad etiladi.

## Muzlatilgan hisobot qiymatlari

Manba eski yillarni qayta hisoblab chiqishi mumkin. Oraliq hisobotga kirgan qiymat
o'zgartirilganda, asli `baseline_value` ustunida saqlanadi:

- metodologiya **1.0** doim hisobotdagi qiymatlardan foydalanadi — natijasi o'zgarmaydi;
- qolgan versiyalar (**1.1**, **1.2**, **1.3**, **1.4**) joriy (yangilangan va qo'lda kiritilgan) qiymatlardan foydalanadi.

Shu sababli qo'lda kiritilgan qiymat 1.0 natijasiga ta'sir qilmaydi.

## SIAT yuklovchisi

1. **Taklif.** Indikatorga SIAT to'plami raqami ko'rsatiladi. Qiymati bor 171 indikatorning
   hammasi uchun taklif boshlang'ich paketda bor (`data/siat_bindings.csv`); operator uni almashtira oladi.
2. **Solishtirish.** To'plam bazadagi qiymatlar bilan taqqoslanadi: nechta qiymat mos, nechtasi
   yangi, o'rtacha farq qancha.
3. **Tasdiq.** Operator dalilni ko'rib bog'lanishni tasdiqlaydi. Tasdiqlanmagan to'plam yuklanmaydi.
4. **Yuklash.** Faqat manba yangilangan bo'lsa (ETag) yuklanadi. Har bir to'plam yuklash jurnaliga
   yoziladi, xom javob saqlanadi (mas'ul xodimning aloqa ma'lumotlarisiz).

Qo'lda kiritilgan qiymat avtomatik yuklashda o'zgarmaydi. Manba ishlamasa, bazadagi oxirgi
qiymatlar o'z holida qoladi; ketma-ket 5 xatodan keyin yuklash to'xtatiladi.

```sh
make siat-check    # barcha takliflarni solishtirish
make siat-sync     # tasdiqlanganlarini yuklash
make quality       # butun panelni qayta tekshirish
```

Avtomatik yuklash: `INDEX_SIAT_SYNC_HOURS=24`.

## API

| Endpoint | Kim | Tavsif |
|---|---|---|
| `GET /quality/rules` | hamma | Qoidalar ro'yxati |
| `GET /quality/summary` | operator, metodolog, admin | Sifat paneli |
| `GET /quality/issues?status=&severity=&rule=&indicator=` | operator, metodolog, admin | Muammolar |
| `POST /quality/issues/{id}/resolve` | operator | `{"action", "comment"}` |
| `POST /quality/scan` | operator | Butun panelni tekshirish |
| `GET /ingest` | operator, metodolog, admin | Yuklash jurnali |
| `GET /ingest/manual/{indicator}/{year}` | operator | 14 hududlik jadval |
| `POST /ingest/manual` | operator | Qo'lda kiritish; `dry_run`, `quarantine` |
| `GET /ingest/siat/bindings` | operator, metodolog, admin | Bog'lanishlar va dalillar |
| `PUT /ingest/siat/bindings/{indicator}` | operator | To'plamni taklif qilish va solishtirish |
| `POST /ingest/siat/bindings/{indicator}/confirm` | operator | Tasdiqlash |
| `POST /ingest/siat`, `GET /ingest/siat` | operator | Yuklashni boshlash va holati |

`POST /ingest/manual` da kritik yoki yaroqsiz qiymat bo'lsa, jadval butunlay rad etiladi (422) va
sabablar `findings` da qaytadi. `quarantine: true` bo'lsa, kritik qiymat karantinga o'tadi.
