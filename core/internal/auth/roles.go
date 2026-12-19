// Package auth foydalanuvchilar, sessiyalar, API kalitlari va rollar asosidagi ruxsatlarni boshqaradi.
package auth

// Role — TT 2-jadvaldagi rollar. Anonim foydalanuvchi Principal = nil bilan ifodalanadi.
type Role string

const (
	Researcher    Role = "researcher"    // ro'yxatdan o'tgan tadqiqotchi
	Agency        Role = "agency"        // idoraviy foydalanuvchi
	Regional      Role = "regional"      // hududiy nazoratchi
	Operator      Role = "operator"      // markaziy operator
	Methodologist Role = "methodologist" // metodologik koordinator
	Admin         Role = "admin"         // tizim administratori
)

var Roles = []Role{Researcher, Agency, Regional, Operator, Methodologist, Admin}

func (r Role) Valid() bool {
	for _, x := range Roles {
		if x == r {
			return true
		}
	}
	return false
}

// Permission — himoyalangan amal.
type Permission string

const (
	PermAPIKeys          Permission = "api_keys"           // o'z API kalitlarini boshqarish
	PermRunsInternal     Permission = "runs.internal"      // e'lon qilinmagan natijalarni ko'rish
	PermRunsCreate       Permission = "runs.create"        // hisob siklini boshlash
	PermRunsPublish      Permission = "runs.publish"       // natijani rasmiy e'lon qilish (E-IMZO)
	PermUsersManage      Permission = "users.manage"       // foydalanuvchilarni boshqarish
	PermAuditRead        Permission = "audit.read"         // audit jurnalini ko'rish
	PermDataEnter        Permission = "data.enter"         // ma'lumot kiritish, yuklash va muammolarni yopish
	PermQualityRead      Permission = "quality.read"       // sifat paneli va yuklash jurnali
	PermAnalyticsRead    Permission = "analytics.read"     // prognoz, xavf zonalari, ssenariy, tuman yetishmovchiligi
	PermGoalpostPropose  Permission = "goalposts.propose"  // chegara qiymatini taklif qilish
	PermGoalpostApprove  Permission = "goalposts.approve"  // chegara qiymatini tasdiqlash
	PermAssignmentsAck   Permission = "assignments.ack"    // topshiriq bilan tanishish
	PermAssignmentsAdmin Permission = "assignments.manage" // hujjat va topshiriqlarni boshqarish
)

// Vakolatlar ajratilgan: administrator foydalanuvchilarni boshqaradi, lekin metodologik
// qarorlar qabul qilmaydi va natijani e'lon qilmaydi; metodolog esa foydalanuvchi yarata olmaydi.
var rolePerms = map[Role][]Permission{
	Researcher: {PermAPIKeys},
	Agency:     {PermAPIKeys, PermAnalyticsRead, PermAssignmentsAck},
	Regional:   {PermAPIKeys, PermAnalyticsRead, PermAssignmentsAck},
	Operator: {PermAPIKeys, PermRunsInternal, PermRunsCreate, PermDataEnter, PermQualityRead, PermAnalyticsRead,
		PermAssignmentsAdmin},
	Methodologist: {PermAPIKeys, PermRunsInternal, PermRunsCreate, PermRunsPublish,
		PermQualityRead, PermAnalyticsRead, PermGoalpostPropose, PermGoalpostApprove},
	Admin: {PermAPIKeys, PermRunsInternal, PermUsersManage, PermAuditRead, PermQualityRead, PermAnalyticsRead,
		PermAssignmentsAdmin},
}

// Can rol ruxsatini tekshiradi.
func (r Role) Can(p Permission) bool {
	for _, x := range rolePerms[r] {
		if x == p {
			return true
		}
	}
	return false
}

// Permissions rolning barcha ruxsatlari (interfeys menyusini qurish uchun).
func (r Role) Permissions() []Permission {
	return append([]Permission(nil), rolePerms[r]...)
}

// Principal — autentifikatsiyadan o'tgan foydalanuvchi.
type Principal struct {
	UserID   int64  `json:"id"`
	Login    string `json:"login"`
	FullName string `json:"full_name"`
	Role     Role   `json:"role"`
	Region   *int   `json:"region,omitempty"`
	OrgID    *int64 `json:"org_id,omitempty"`
	Via      string `json:"via"` // session | api_key
	KeyID    int64  `json:"-"`
	KeyLimit int    `json:"-"`
}

// Can nil (anonim) principal uchun ham xavfsiz.
func (p *Principal) Can(perm Permission) bool {
	return p != nil && p.Role.Can(perm)
}
