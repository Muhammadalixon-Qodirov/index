# Qaror va topshiriqlar

Modul lex.uz dagi qonun, farmon va qarorlarni kuzatadi, ulardan topshiriqlarni ajratadi va
mas'ul xodimga yetkazadi. Hujjat bilan kim tanishgani alohida jadvalda ko'rinadi.

## Ish tartibi

1. **Yig'ish.** lex.uz ning yangi hujjatlar lentasi o'qiladi: qonunlar, Prezident farmon va
   qarorlari, hukumat qarorlari. Matni hali chiqmagan hujjat (faqat PDF) «matni kutilmoqda»
   holatida turadi va keyingi tekshiruvda qayta so'raladi.
2. **Ajratish.** Har bir banddan ijrochi, hamijrochi, muddat, mablag' manbasi, INDEX yo'nalishi va
   hudud olinadi. Qoidalar aniq yozilgan, til modeli ishlatilmaydi: bir xil matn har doim bir xil
   natija beradi.
3. **Tekshirish.** Operator topshiriqlarni asl matn bilan solishtiradi, kerak bo'lsa ajratilgan
   maydonlarni tuzatadi va yuboradi. Shu paytgacha hujjatni boshqa hech kim ko'rmaydi. Hujjat
   matnining o'zi tahrirlanmaydi.
4. **Yetkazish.** Idoraviy foydalanuvchi o'z tashkilotiga berilgan topshiriqlarni, hududiy
   nazoratchi esa o'z hududiga tegishli hammasini ko'radi.
5. **Tanishish.** Hududiy nazoratchi «Tanishdim» belgisini imzo bilan, idora xodimi oddiy tugma
   bilan qo'yadi. Hujjatni ochish va u bilan tanishish alohida yoziladi.
6. **Nazorat.** Operator kim ochgani, kim tanishgani va kim ochmaganini ko'radi.

lex.uz dagi matn keyin o'zgarsa, hujjat yangi tahrir bilan qayta tekshiruvga tushadi. Yuborilgach,
mas'ullar u bilan qayta tanishadi.

## Xabarnomalar

| Xabar | Qachon |
|---|---|
| Yangi hujjat | operator yuborganda |
| Matn o'zgargan | yangi tahrir yuborilganda |
| Hali tanishilmagan | yuborilganidan 3 kun o'tgach |
| Muddat yaqin | muddatga 7 kun qolganda, faqat ijrochiga |

Xabarlar kabinetda ko'rinadi. `INDEX_SMTP_ADDR` berilsa, pochtaga ham yuboriladi.

## Aniqlik

Uchta hujjatdagi 49 ta topshiriq natijani ko'rmasdan qo'lda belgilab chiqilgan
(`core/internal/legal/testdata/gold.csv`). Birinchi ustun dastlabki, ya'ni mustaqil sinov natijasi.
Ikkinchisi qoidalar shu hujjatlardagi xatolar bo'yicha tuzatilgandan keyingi natija, shuning uchun
u yangi hujjatlardagi aniqlikni bildirmaydi.

| O'lchov | Birinchi sinov | Tuzatishdan keyin |
|---|---|---|
| Topilganlarning to'g'risi | 42/42 (100%) | 46/46 (100%) |
| Mavjudlaridan topilgani | 42/49 (86%) | 46/49 (94%) |
| Ijrochi to'g'ri | 37/42 (88%) | 45/46 (98%) |
| Hamijrochi to'g'ri | 40/42 (95%) | 44/46 (96%) |
| Muddat to'g'ri | 42/42 (100%) | 46/46 (100%) |

Topshiriq tushib qolishi yoki ijrochi noto'g'ri aniqlanishi mumkin. Operator tekshiruvi shuning
uchun majburiy. Yo'nalish va mablag' manbasi ajratilishi bu to'plamda o'lchanmagan.

## Chegaralar

- **regulation.gov.uz ulanmagan.** Saytning `robots.txt` fayli avtomatik o'qishni butunlay
  taqiqlaydi. Ulanish uchun sayt egasi bilan kelishuv kerak.
- **Ijro holati yuritilmaydi.** Tizim muddatni eslatadi, lekin topshiriq bajarilganini bilmaydi.
  Bu texnik topshiriqda ikkinchi bosqichga qoldirilgan.
- **Imzo namoyish rejimida.** «Tanishdim» imzosi E-IMZO o'rniga parol bilan tasdiqlanadi va yuridik
  kuchga ega emas.
- **Hujjat matni o'zbek tilida.** Rus va ingliz interfeysida ham topshiriq asl tilida ko'rsatiladi.
- Hujjatlar indeks hisobiga ta'sir qilmaydi.

## Buyruqlar

```sh
make seed                              # 31 ta haqiqiy hujjat bilan boshlang'ich paket
INDEX_LEX_SYNC_HOURS=24 make run       # lex.uz ni har kuni tekshirish
./bin/indexd documents -out data/legal/documents 8087560   # hujjatni paketga saqlash
```

Ijrochilar reyestri: `data/legal/executors.csv`. Tashkilotga ijrochi «Foydalanuvchilar» sahifasida
biriktiriladi. Yo'nalish kalit so'zlari: `data/legal/direction_keywords.csv`.
