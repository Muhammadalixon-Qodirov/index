# Yordamchi

Yordamchi oddiy tilda berilgan savolga rasmiy natija va tekshirilgan hujjatlar asosida javob beradi.
Har bir sahifaning pastki burchagidagi bulut tugmadan ochiladi, to'liq sahifasi `/uz/ask`, API: `POST /api/v1/ask`. O'zbek (lotin va kirill), rus va ingliz tillarini tushunadi.

## Qanday ishlaydi

1. **Savolni tushunish.** Savoldan mavzu, hudud, tuman, yo'nalish, ko'rsatkich va yil ajratiladi
   (`core/internal/ask/understand.go`, so'zlar ro'yxati `lexicon.go`).
2. **Ma'lumotni olish.** Qiymatlar bazadan o'qiladi: joriy metodologiyaning e'lon qilingan sikli,
   statistik ko'rsatkichlar (hudud va respublika), tumanlar bazasi, operator tekshirib yuborgan hujjatlar.
3. **Javob yozish.** Matn tayyor qoliplardan tuziladi (ko'p qismli javobdagi qisqa xulosa bundan mustasno). Javob ostida qaysi sikl, ko'rsatkich yoki
   hujjat bandi ishlatilgani ko'rsatiladi. Hujjat matni aynan keltiriladi.

Ma'lumot bo'lmasa, yordamchi buni ochiq aytadi va javobi bor savollarni taklif qiladi. Hududlarni
farqlamaydigan yo'nalish (masalan, 1.0 siklida «Uy-joy») bo'yicha o'rin aytilmaydi.

Prognoz va xavf zonalari faqat kabinetga kirgan va huquqi bor xodimga ko'rsatiladi.

## Til modeli va vositalar

Til modeli ixtiyoriy. U ulangan bo'lsa, ko'p qismli va og'zaki savollar uchun **reja** tuzadi: qaysi
vositalar (tool) qaysi tartibda kerak. Bitta savolga beshtagacha vosita birga ishlaydi, keyingi qadam
oldingisining natijasidan foydalanishi mumkin.

```
savol → model reja tuzadi → kodlar reyestr bilan tekshiriladi → vositalar bazadan hisoblaydi
      → natijalar bitta javobga yig'iladi → model qisqa xulosa yozadi → xulosadagi sonlar tekshiriladi
```

Misol: «Eng kambag'al viloyatning zaif tomonlari nima va u yerga qanday topshiriqlar berilgan?»

1. `ranking` kambag'allik darajasi bo'yicha, birinchisi Xorazm viloyati;
2. `strengths_weaknesses`, hudud `$1`, ya'ni 1-qadamda topilgan hudud;
3. `documents`, hudud yana `$1`.

Vositalar `core/internal/ask/tools.go` da: `region_profile`, `ranking`, `indicator_value`, `national_value`,
`compare_regions`, `trend`, `strengths_weaknesses`, `inequality`, `district`, `district_ranking`, `documents`,
`forecast`, `risk_zones`, `explain`, `not_available`.

- Jadval va javob matni qolipdan tuziladi, undagi sonlar bazadan olinadi.
- Model faqat bir necha natijani bog'laydigan 1–2 gaplik xulosani yozadi (`summary.go`). Undagi har bir son
  natijada bo'lishi va o'sha hududga tegishli bo'lishi shart. Bitta son mos kelmasa, xulosa ko'rsatilmaydi.
- Mavjud bo'lmagan hudud yoki ko'rsatkich rad etiladi. Oldingi qadam hudud topmasa, bog'liq qadam bajarilmaydi.
- `forecast` va `risk_zones` huquqi yo'q foydalanuvchiga ochilmaydi, natijasi hech qachon modelga yuborilmaydi.
- Har bir so'zi tushunilgan sodda savol, salomlashish va davomiy savolda model chaqirilmaydi.
- Model javob bermasa yoki limiti tugasa, ro'yxatdagi keyingi model, keyin qoidalar ishlaydi.
- Takror savol uchun reja va xulosa xotiradan olinadi. Kalit sifatida savol matni emas, xeshi saqlanadi.

Modelga savol matni, oldingi savolning mavzusi, hudud va yo'nalish nomlari, xulosa uchun esa ochiq natijalar
yuboriladi. Pochta manzili, telefon va uzun raqamlar oldin yashiriladi. Tashqi xizmat ishlatilishi sahifada
yozilgan. Savol tashqariga chiqmasligi kerak bo'lsa, xuddi shu sozlama bilan o'z serverdagi model ulanadi.

```sh
INDEX_LLM_URL=https://api.groq.com/openai/v1 INDEX_LLM_KEY=<kalit> \
INDEX_LLM_MODEL=openai/gpt-oss-120b,openai/gpt-oss-20b,qwen/qwen3.8-27b make run
INDEX_LLM_URL=http://127.0.0.1:8081/v1 INDEX_LLM_MODEL=<model> make run   # vLLM yoki llama.cpp
```

## Suhbat, tarix va limitlar

- **Kontekst.** Davomiy savol («Buxoroda-chi?») shu suhbatdagi oxirgi tushunilgan savolga bog'lanadi. Qaysi savol
  davom etayotgani yozish maydoni ustida ko'rinadi, «Yangi suhbat» uni uzadi.
- **Tarix.** Oxirgi 10 ta savol va javobi faqat foydalanuvchi brauzerida (`localStorage`) turadi, serverga yozilmaydi.
  Prognoz va xavf zonalari haqidagi javob saqlanmaydi. Tarixni bir tugma bilan o'chirish mumkin.
- **Limit.** Bitta mijozga soatiga 200 ta savol, ketma-ket ko'pi bilan 30 ta. Shundan 40 tasida til modeli ishlatiladi,
  undan keyin qoidalar javob beradi. 5 ta va undan kam qolganda oynada yoziladi.

## Aniqlik

`core/internal/ask/testdata/questions.csv` da 104 ta savol bor: 64 tasi sozlash, 40 tasi sinov uchun.

| To'plam | Birinchi urinish | Hozir |
|---|---|---|
| Sinov (40) | 39 | 39 |
| Keyin tuzilgan og'zaki savollar (27) | 22 | xatolari tuzatilib, sozlash to'plamiga qo'shildi |

Savollarni qoidalarni yozgan muallif tuzgan. Haqiqiy foydalanuvchilar savollarida natija pastroq
bo'lishi mumkin.

## Cheklovlar

- Jadvaldagi natija modelsiz, faqat qoidalar bilan olingan. Groq modellari bilan
  20 ga yaqin savol qo'lda tekshirilgan, katta to'plamda o'lchanmagan.
- Xulosa tekshiruvi sonlarni solishtiradi, gapning ma'nosini emas. Aniq natija jadvalda turadi.
- Bepul Groq hisobida har bir model uchun so'rovlar soni cheklangan. Limit tugasa, qoidalar ishlaydi.
- Yordamchi ball tarkibini ko'rsatadi, lekin hayotdagi sababni isbotlamaydi.
- Savol matni jurnalga yozilmaydi. Uzunligi 500 belgigacha.
