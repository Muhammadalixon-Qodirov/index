# Yordamchi

Yordamchi oddiy tilda berilgan savolga rasmiy natija va tekshirilgan hujjatlar asosida javob beradi.
Sahifa: `/uz/ask`, API: `POST /api/v1/ask`. O'zbek (lotin va kirill), rus va ingliz tillarini tushunadi.

## Qanday ishlaydi

1. **Savolni tushunish.** Savoldan mavzu, hudud, tuman, yo'nalish, ko'rsatkich va yil ajratiladi
   (`core/internal/ask/understand.go`, so'zlar ro'yxati `lexicon.go`).
2. **Ma'lumotni olish.** Qiymatlar bazadan o'qiladi: joriy metodologiyaning e'lon qilingan sikli,
   statistik ko'rsatkichlar (hudud va respublika), tumanlar bazasi, operator tekshirib yuborgan hujjatlar.
3. **Javob yozish.** Matn tayyor qoliplardan tuziladi. Javob ostida qaysi sikl, ko'rsatkich yoki
   hujjat bandi ishlatilgani ko'rsatiladi. Hujjat matni aynan keltiriladi.

Ma'lumot bo'lmasa, yordamchi buni ochiq aytadi va javobi bor savollarni taklif qiladi. Hududlarni
farqlamaydigan yo'nalish (masalan, 1.0 siklida «Uy-joy») bo'yicha o'rin aytilmaydi.

Prognoz va xavf zonalari faqat kabinetga kirgan va huquqi bor xodimga ko'rsatiladi.

## Til modeli va vositalar

Til modeli ixtiyoriy. U ulangan bo'lsa, savolga mos vositani (tool) tanlaydi va argumentlarini to'ldiradi.
Bir savolga uchtagacha vosita ishlatilishi mumkin, natijalari bitta javobga yig'iladi.

```
savol → model vosita tanlaydi → kodlar reyestr bilan tekshiriladi → vosita bazadan hisoblaydi → javob qolipdan yoziladi
```

Vositalar `core/internal/ask/tools.go` da: `region_profile`, `ranking`, `indicator_value`, `national_value`,
`compare_regions`, `trend`, `strengths_weaknesses`, `inequality`, `district`, `district_ranking`, `documents`,
`forecast`, `risk_zones`, `explain`, `not_available`.

- Javob matni va raqamlarni model yozmaydi, vosita natijasi ham unga qaytarilmaydi.
- `forecast` va `risk_zones` huquqi yo'q foydalanuvchiga model orqali ham ochilmaydi.
- Mavjud bo'lmagan hudud yoki ko'rsatkich rad etiladi, o'rniga boshqasi ko'rsatilmaydi.
- Model javob bermasa, limit tugasa yoki yaroqli vosita tanlamasa, qoidalar natijasi ishlatiladi.
- Salomlashish, davomiy savol va mavzudan tashqariligi aniq savollarda model chaqirilmaydi.

Modelga savol matni, oldingi savolning mavzusi va hudud, yo'nalish nomlari yuboriladi. Pochta manzili,
telefon va uzun raqamlar yuborishdan oldin yashiriladi. Tashqi xizmat ishlatilishi sahifada yozilgan.
Ma'lumot tashqariga chiqmasligi kerak bo'lsa, xuddi shu sozlama bilan o'z serverdagi model ulanadi.

```sh
INDEX_LLM_URL=https://api.groq.com/openai/v1 INDEX_LLM_MODEL=<model> INDEX_LLM_KEY=<kalit> make run
INDEX_LLM_URL=http://127.0.0.1:8081/v1 INDEX_LLM_MODEL=<model> make run   # vLLM yoki llama.cpp
```

## Aniqlik

`core/internal/ask/testdata/questions.csv` da 104 ta savol bor: 64 tasi sozlash, 40 tasi sinov uchun.

| To'plam | Birinchi urinish | Hozir |
|---|---|---|
| Sinov (40) | 39 | 39 |
| Keyin tuzilgan og'zaki savollar (27) | 22 | xatolari tuzatilib, sozlash to'plamiga qo'shildi |

Savollarni qoidalarni yozgan muallif tuzgan. Haqiqiy foydalanuvchilar savollarida natija pastroq
bo'lishi mumkin.

## Cheklovlar

- Jadvaldagi natija modelsiz, faqat qoidalar bilan olingan. Vosita tanlash soxta server yordamida sinalgan.
- Yordamchi ball tarkibini ko'rsatadi, lekin hayotdagi sababni isbotlamaydi.
- Savol matni jurnalga yozilmaydi. Uzunligi 500 belgigacha, mijoz uchun soatiga 600 ta savol.
