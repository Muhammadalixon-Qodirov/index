package ask

// Lug'at: o'zbekcha (tutuq belgisiz), ruscha va inglizcha o'zaklar. «|» — muqobil, bo'sh joy — ketma-ket
// so'zlar, «=» — to'liq mos kelishi shart.

type entry struct {
	code    string
	phrases string
}

var regionStems = map[int]string{
	1735: "qoraqalpog|каракалпак|karakalpak|=qqr", 1703: "andijon|андижан|andijan|andizhan", 1706: "buxoro|бухар|bukhar",
	1708: "jizzax|джизак|jizzakh|jizax", 1710: "qashqadar|кашкадар|kashkadar|qashqa", 1712: "navoiy|навои|navoi",
	1714: "namangan|наманган", 1718: "samarqand|самарканд|samarkand", 1722: "surxondar|surxon|сурхан|surkhan",
	1724: "sirdar|сырдар|syrdar", 1730: "fargona|ферган|fergana|farghona|ferghana", 1733: "xorazm|хорезм|khorezm|xorezm|khorazm",
}

const (
	cityCode, provinceCode = 1726, 1727
	tashkent               = "toshkent|ташкент|tashkent"
)

// directionStems tartibi muhim: aniqroq ibora oldin turadi.
var directionStems = []entry{
	{"RI", "raqamli infratuz|raqamli|raqamlash|цифров|digital|internet|интернет"},
	{"TI", "talim|inson kapital|образован|человеческ капитал|educat|human capital|maorif"},
	{"DM", "daromad|boylik|=boy|=boyroq|=rich|=richest|wealthiest|богат|доход|имуществ|income|wealth"},
	{"AS", "salomat|sogliq|sihat|tibbiyot|здоров|здравоох|медицин|health"},
	{"MB", "mehnat bozor|bandlik|bandligi|ish orin|рынок труда|рынк труда|занятост|labour market|labor market|employment|jobs"},
	{"UJ", "uy joy|turmush sharoit|жиль|жилищ|housing|living condition"},
	{"HI", "infratuzilma|инфраструктур|infrastructure"},
	{"KM", "kambagal|mahrumlik|бедност|депривац|poverty|deprivation"},
	{"IS", "institutsional|boshqaruv sifat|институцион|institutional|governance"},
	{"EK", "ekolog|atrof muhit|tabiat|эколог|окружающ|ecolog|environment"},
	{"AM", "mobillik|avlodlararo|мобильност|межпоколен|mobility|intergeneration"},
	{"XJ", "xavfsizlik|jinoyatchilik|безопасност|преступност|safety|crime"},
}

// indicatorStems — ko'p so'raladigan ko'rsatkichlarning xalq tilidagi nomlari.
var indicatorStems = []entry{
	{"DM-007", "ish haq|oylik maosh|oylik ish|ortacha oylik|maosh|зарплат|заработн плат|wage|salary|salaries"},
	{"DM-001", "yalpi ichki mahsulot|yalpi hududiy mahsulot|=yaim|=yahm|=ввп|=врп|=gdp|=grp|валов"},
	{"DM-003", "jon boshiga umumiy daromad|jon boshiga daromad|доход на душу|income per capita"},
	{"DM-008", "sanoat|промышлен|industr"},
	{"KM-001", "kambagal|бедн|=poor|=poorest|poverty|kambagallik daraja|kambagallik foiz|уров бедност|уровен бедност|poverty rate|poverty level"},
	{"KM-002", "kam taminlangan|малообеспечен"},
	{"KM-005", "pensiya miqdor|ortacha pensiya|oylik pensiya|размер пенси|средн пенси|average pension"},
	{"MB-006", "ishsizlar son|число безработ|численност безработ|количеств безработ|number of unemployed"},
	{"MB-017", "ishsiz|безработ|unemploy"},
	{"RI-006", "mobil aloqa|mobil abonent|мобильн связ|мобильн абонент|mobile"},
	{"RI-005", "internet|интернет"},
	{"DM-014", "inflyatsiya|narx osish|narxlar indeks|istemol narx|инфляц|рост цен|потребительск цен|inflation|consumer price"},
	{"MB-003", "iqtisodiy faollik|экономическ активн"},
	{"MB-014", "korxona|предприят|enterprise|compan"},
	{"AS-029", "shifokor|vrach|врач|doctor|physician"},
	{"AS-030", "shifoxona orin|koyka|больничн ко|hospital bed"},
	{"AS-026", "shifoxona|kasalxona|больниц|hospital"},
	{"AS-009", "umr|продолжительност жизн|life expectancy"},
	{"AS-018", "godak|chaqaloq|младенческ|infant"},
	{"AS-024", "onalar olim|материнск|maternal"},
	{"AS-006", "olim koef|olim daraja|смертност|mortality|death rate"},
	{"AS-003", "tugilish|рождаемост|birth rate"},
	{"TI-002", "bogcha|maktabgacha|детск сад|дошкольн|kindergarten|preschool"},
	{"TI-005", "oqituvchi|muallim|учител|teacher"},
	{"TI-007", "oquvchi|школьник|pupil"},
	{"TI-006", "maktab|школ|school"},
	{"TI-022", "talaba|студент|student"},
	{"TI-023", "universitet|=ott|=otm|вуз|университет|universit"},
	{"HI-005", "ichimlik suv|toza suv|питьев вод|drinking water"},
	{"HI-007", "kanalizats|канализац|sewer"},
	{"HI-009", "tabiiy gaz|=gaz|природн газ|natural gas"},
	{"HI-015", "investits|инвестиц|investment"},
	{"UJ-013", "uy joy bilan taminla|обеспеченност жиль"},
	{"UJ-001", "zichlig|плотност населен|population density"},
	{"HI-018", "aholi son|doimiy aholi|aholisi|численност населен|населени|population"},
	{"XJ-001", "jinoyat|преступлен|crimes"},
	{"XJ-003", "ogrilik|краж|theft"},
	{"AM-001", "ajralish|ajrim|развод|divorce"},
	{"AM-002", "nikoh|toy son|брак|marriage"},
	{"EK-001", "ifloslan|chiqindi gaz|загрязн|выброс|pollut|emission"},
}

// nationalStems — faqat respublika bo'yicha e'lon qilinadigan ko'rsatkichlar.
var nationalStems = []entry{
	{"GINI", "jini|djini|=gini|джини"},
	{"DECILE", "detsil|decil|децил"},
}

// metricStems — tumanlar kesimida bor ko'rsatkichlar.
var metricStems = []entry{
	{"WAGE", "ish haq|oylik|maosh|зарплат|заработн|wage|salary"}, {"DOCTORS", "shifokor|vrach|врач|doctor"},
	{"BEDS", "shifoxona|koyka|kasalxona|больнич|bed"}, {"CLINICS", "poliklinik|поликлин|clinic"},
	{"INFANT_DEATHS", "godak|chaqaloq|младен|infant"}, {"UNEMPLOYMENT", "ishsiz|безработ|unemploy"},
	{"EMPLOYMENT", "bandlik|bandligi|занятост|employment"}, {"SMALL_BUSINESS", "biznes|tadbirkor|бизнес|предприним|business"},
	{"RETAIL", "savdo|торговл|retail"}, {"SERVICES", "xizmat|услуг|service"}, {"INVESTMENT", "investits|инвестиц|investment"},
	{"WATER", "suv|вод|water"}, {"SEWERAGE", "kanalizats|канализац|sewer"}, {"GAS", "gaz|газ|gas"}, {"NEW_HOUSING", "uy joy|жиль|housing"},
}

// Savol turini bildiruvchi iboralar.
const (
	askForecast = "prognoz|bashorat|kelajak|kelgusi|keladi yil|kelas yil|boladi|kutilyap|kutilmoqda|прогноз|будущ|ожида|=будет|forecast|predict|future|=will|expect"
	askRisk     = "xavf zona|xavfli hudud|xavf ostida|xatar|зон риск|зона риск|риск|risk"
	askDocs     = "qaror|farmon|topshiriq|qonun|hujjat|постановлен|указ|поручен|закон|документ|решени|decree|resolution|assignment|law|=laws|document"
	askRecent   = "oxirgi oy|songgi oy|otgan oy|bu oy|shu oy|последн месяц|прошл месяц|этом месяц|last month|past month|this month"
	askAmount   = "qancha|nechchi|necha|сколько|каков|how much|how many|=what =is"
	askWeak     = "zaif|kamchilik|muammo|orqada|oqsa|слаб|проблем|отста|weak|problem|lagging|behind"
	askStrong   = "kuchli|yutuq|ustun|afzal|сильн|достижен|преимуществ|strong|strength|advantage"
	askCompare  = "solishtir|taqqosla|qiyosla|=yoki|сравни|сопостав|сравнен|=или|compare|comparison|versus|=vs|=or"
	askGap      = "tengsiz|tafovut|tabaqalash|farqi|farq|notenglik|неравен|разрыв|расслоен|дифференц|inequal|=gap|disparit|=iti|yaqinlash|konvergens|сближ|конверген|converg"
	askBetween  = "orasida|ortasida|между|between|across"
	askChange   = "ozgar|osdi|osgan|osyap|osish|yaxshilan|yomonlash|pasay|tushdi|kamay|dinamik|tendens|=beri|songgi yil|oxirgi yil|измен|вырос|рост|улучш|ухудш|снизил|динамик|тенденц|с год|change|grew|grow|improv|declin|trend|since"
	askRank     = "reyting|orin|birinchi|yetakchi|oxirgi|рейтинг|мест|лидер|перв|последн|rank|first|leading|leader|=top|last place"
	askBest     = "eng yaxshi|yaxshi|yetakchi|birinchi|lider|лучш|лидер|перв|best|first|leading|leader|=top"
	askWorst    = "eng yomon|yomon|zaif|orqada|oqsa|oxirgi|qoloq|худш|отста|последн|слаб|worst|weakest|behind|lagging|last"
	askHigh     = "yuqori|=kop|katta|baland|qimmat|высок|больш|=много|highest|most|largest|higher"
	askLow      = "past|=kam|kichik|arzon|низк|меньш|=мало|lowest|least|fewest|smallest|lower"
	askWhich    = "qaysi|qayer|kim|какая|какой|каком|какие|каких|где|which|where|what region|who"
	askPlace    = "viloyat|hudud|mintaqa|област|регион|region|province"
	askDistrict = "tuman|район|district"
	askWhy      = "nega|=nima uchun|nima sabab|sabab|почему|причин|=why|reason"
	askAdvice   = "nima qil|qanday yordam|yordam ber|tavsiya|maslahat|что делать|что нужно|как помоч|рекоменд|what should|how to help|how can we help|recommend|advice"
	askJoin     = "=va|=bilan|=hamda|keyin|shuningdek|=и|=а|также|затем|=and|=then|=also"
	askTimes    = "barobar|=marta|во сколько раз|how many times"
	askCountry  = "respublika|ozbekiston|mamlakat|=yurtimiz|yurtimizda|узбекистан|республик|стран|uzbekistan|country|national"
	askSelf     = "sen nima|siz nima|nimalarni bila|nimani bila|chatgpt|=bot|=botmisan|robot|sen kim|siz kim|=kimsan|=kimsiz|nima qila ol|ismi|=кто =ты|=кто =вы|что ты уме|что вы уме|что ты може|who are you|what can you|how do you work"
	greetings   = "salom|assalom|=alaykum|=rahmat|здравств|привет|добрый|спасибо|=hello|=hi|=thanks|thank you"
	valley      = "vodiy|долин|valley"
	askMine     = "mening|=menga|hududim|viloyatim|=мо|мой|моя|мне|=my|=mine|=me"

	askMethod  = "qanday hisobla|ishon|togrimi|доверя|достоверн|trust|reliab|accura|hisoblan|hisoblash|formula|metodolog|nechta indikator|indikatorlar son|nechta korsatkich|как счита|рассчит|расчет|вычисл|методолог|формул|сколько индикатор|calculat|comput|methodolog|how many indicator"
	askSources = "qayerdan|manba|откуда|источник|where does the data|where do the data|source"
	askMeaning = "nima|nimani anglat|=degani|tushuntir|что|означа|объясни|=what|mean|explain|definition"
)

// terms — tushuntiriladigan atamalar.
var terms = []entry{
	{"affected", "tasirlangan|затронут|affected"},
	{"clusters", "=k1|=k2|=k3|=k4|toifa|klaster|групп|кластер|tier|cluster"},
	{"goalposts", "=p5|=p95|persentil|перцентил|percentile|chegara qiymat"},
	{"iti", "=iti|=ити|tengsizlik indeks|индекс неравен|inequality index"},
	{"hithi", "=hithi|=хити|hudud indeks|indeks|индекс|index"},
	{"compass", "kompas|компас|compass"},
	{"directions", "nechta yonalish|qanday yonalish|yonalishlar|какие направлен|сколько направлен|which directions|directions"},
}

// fillers — ma'no qo'shmaydigan so'zlar; qolgan tushunilmagan so'z savol mavzudan tashqariligini bildirishi mumkin.
const fillers = "nechchi|qanday|qanaqa|qancha|qanch|necha|nima|qaysi|qayer|qachon|=va|=bilan|=ham|=u|=bu|shu|=ushbu|=bor|bormi|=yoq|=edi|=ekan|ekanlig|=eng|=uchun|haqida|haqda|togrisida|boyicha|=oid|tegishli|kesim|holat|vaziyat|ahvol|malumot|korsat|ayt|=ber|bering|bersang|berish|iltimos|=men|=biz|bizga|=siz|olgan|=ol|turibdi|turadi|=tur|=edi|bolgan|boldi|=bol|sodir|viloyat|hudud|mintaqa|respublik|ozbekiston|=yil|yilda|yili|yildan|yillar|yilgacha|=oy|hozir|bugun|=kun|ball|bali|foiz|=soni|=son|sonini|ortacha|umumiy|jami|daraja|korsatkich|indikator|yonalish|soha|=ishlat|ishlatil|foydalan|tizim|=index|chiq|yangi|=asosiy|royxat|=barcha|hamma|natija|=dan|=ga|=da|=mi|=ning|=ni|=chi|korish|qol|qolgan|=esa|nisbat|yetarli|хватает|достаточно|enough|=aholi|=kishi|=odam|=кто|=что|=как|какая|какой|каком|какие|каков|=в|=во|=на|=по|=и|=а|=у|=о|=об|=для|=из|=с|=со|=за|=к|=ли|=есть|=это|=где|сколько|=год|году|года|годы|лет|област|регион|республик|узбекистан|ситуац|положен|состоян|дел|данн|покаж|расскаж|скаж|=мне|пожалуйст|показател|индикатор|направлен|средн|=уровень|=самый|=самая|=самые|=самой|=самое|=наиболее|балл|город|процент|стран|стои|занима|обстоят|=его|=ее|=их|=the|=is|=are|=of|=in|=a|=an|=for|=to|=on|=at|=by|=with|=and|=does|=do|=did|=was|=were|=be|=how|=what|=which|=where|=who|=when|=there|=it|=its|=has|=have|=much|=many|region|province|uzbekistan|republic|city|year|data|show|tell|about|give|please|situation|status|doing|score|average|level|indicator|direction|number|percent|points|current|now|latest|=index|=all|=me|=us"

// outside — tizimda yo'qligi aniq bo'lgan mavzular: bunday savolga hudud nomi uchrasa ham javob berilmaydi.
const outside = "uyimga|uyimizga|ob havo|погод|weather|retsept|рецепт|recipe|=osh|prezident kim|president|президент|bitkoin|биткоин|bitcoin|dollar|доллар|valyuta|валют|=kurs|kursi|futbol|футбол|football|chempion|чемпион|champion|film|кино|movie|qoshiq|музык|=song|=songs|hazil|latifa|анекдот|шутк|joke|=mer|=мэр|mayor|hokim kim|qozog|казах|kazakh|qirgiz|кыргыз|киргиз|kyrgyz|tojik|таджик|tajik|turkman|туркмен|turkmen|afgon|афган|afghan|rossiya|росси|russia|xitoy|кита|china|amerika|америк|america|turkiya|турци|turkey|germani|герман|germany|london|лондон|moskva|москв|moscow"
