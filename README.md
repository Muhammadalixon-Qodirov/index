# INDEX

**Hududlarning ijtimoiy tabaqalashuvini monitoring qilish va strategik tartibga solish axborot tizimi.**

INDEX O'zbekistonning 14 ta hududini yagona o'lchov bilan baholaydi, hududlar orasidagi farq
kengayayotgani yoki qisqarayotganini ko'rsatadi, har bir hudud uchun tartibga solish choralari
bo'yicha tavsiya beradi hamda hududga tegishli yangi qaror va topshiriqlarni mas'ul rahbarga
yetkazib, ular bilan tanishilganini nazorat qiladi.

| Qism | Texnologiya |
|---|---|
| `core/` | Go — API, hisoblash yadrosi, auth, audit, qarorlar moduli |
| `analytics/` | Python — prognoz, anomaliyalar, sezgirlik tahlili, topshiriq ajratish |
| `web/` | Next.js + TypeScript — ochiq, yopiq va ma'muriy qism (uz / ru / en) |
| `db/` | PostgreSQL migratsiyalari |
| `data/` | Hududlar, yo'nalishlar, indikatorlar, panel ma'lumotlari, nazorat qiymatlari |

## Tez boshlash

Talablar: Go 1.25+, PostgreSQL 16+ (lokal klaster `make db-init` bilan yaratiladi).

```sh
make db-init     # .pgdata/ da PostgreSQL, port 5433
make migrate     # sxemani yaratish
make seed        # data/ paketini yuklash
make compute     # hisob sikli (joriy metodologiya) — natija bazaga yoziladi
make run         # API: http://localhost:8080/api/v1/meta
make test        # unit va integratsion testlar
make verify      # oraliq hisobot natijalarini bazasiz qayta hosil qilish
```

Hisoblash metodologiyasi va hisobot bilan solishtirish: [`docs/metodologiya.md`](docs/metodologiya.md).

| Endpoint | Tavsif |
|---|---|
| `GET /api/v1/meta` | Xizmat holati, joriy metodologiya, ma'lumot hajmi |
| `GET /api/v1/regions`, `/regions/{soato}` | Hududlar reyestri |
| `GET /api/v1/directions` | 12 yo'nalish va ularning guruhlari |
| `GET /api/v1/indicators?direction=&status=` | Indikatorlar reyestri, qamrov statistikasi bilan |
| `GET /api/v1/indicators/{code}` | Indikator pasporti va manbasi |
| `GET /api/v1/indicators/{code}/observations?region=&from=&to=&scope=` | Xom qiymatlar |
| `GET /api/v1/methodology/versions` | Metodologiya versiyalari |
| `GET /api/v1/sources` | Ma'lumot manbalari |
| `GET /api/v1/geo/regions` | Hudud chegaralari (GeoJSON) |
| `GET /api/v1/runs?methodology=&status=&limit=` | Hisob sikllari |
| `GET /api/v1/runs/{id}` | Sikl holati, 10 bosqich va ko'rsatkichlari |

Xatolar RFC 9457 formatida: [`docs/api/problems.md`](docs/api/problems.md).

Ishlab chiqish rejasi: [`docs/REJA.md`](docs/REJA.md) · Ma'lumot paketi: [`data/README.md`](data/README.md)
