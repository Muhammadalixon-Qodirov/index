package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/config"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/store"
)

// secretInput maxfiy qiymatni muhit o'zgaruvchisidan yoki stdin dan o'qiydi.
func secretInput(envKey, prompt string) (string, error) {
	if v := os.Getenv(envKey); v != "" {
		return v, nil
	}
	fmt.Fprint(os.Stderr, prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("%s o'rnatilmagan va stdin bo'sh", envKey)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func cmdUser(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) == 0 || args[0] != "add" {
		return errors.New("foydalanish: indexd user add -login L -name N -role R [-region SOATO] [-org NOM -org-kind TUR]")
	}
	fs := flag.NewFlagSet("user add", flag.ContinueOnError)
	login := fs.String("login", "", "login")
	name := fs.String("name", "", "to'liq ism")
	role := fs.String("role", "", "rol: "+fmt.Sprint(auth.Roles))
	region := fs.Int("region", 0, "hudud SOATO kodi (hududiy nazoratchi uchun)")
	org := fs.String("org", "", "tashkilot nomi (idoraviy foydalanuvchi uchun); bo'lmasa yaratiladi")
	orgKind := fs.String("org-kind", "agency", "yangi tashkilot turi: "+fmt.Sprint(auth.OrgKinds))
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	password, err := secretInput("INDEX_NEW_PASSWORD", "Parol: ")
	if err != nil {
		return err
	}
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	u := auth.NewUser{Login: *login, FullName: *name, Role: auth.Role(*role), Password: password}
	if *region != 0 {
		u.Region = region
	}
	svc := auth.NewService(pool, cfg.SessionTTL)
	if *org != "" {
		orgID, err := svc.EnsureOrg(ctx, auth.NewOrg{Name: *org, Kind: *orgKind})
		if err != nil {
			return err
		}
		u.OrgID = &orgID
	}
	id, err := svc.CreateUser(ctx, u, nil, "")
	if err != nil {
		return err
	}
	fmt.Printf("foydalanuvchi yaratildi: id=%d login=%s rol=%s\n", id, strings.ToLower(*login), *role)
	return nil
}

func cmdPublish(ctx context.Context, cfg config.Config, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	runID := fs.Int64("run", 0, "sikl identifikatori")
	login := fs.String("login", "", "imzolovchi metodolog logini")
	if err := fs.Parse(args); err != nil {
		return err
	}
	password, err := secretInput("INDEX_SIGN_PASSWORD", "Imzoni tasdiqlash paroli: ")
	if err != nil {
		return err
	}
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := publishAs(ctx, pool, cfg, *runID, *login, password); err != nil {
		return err
	}
	log.Info("natija rasmiy e'lon qilindi", "run", *runID, "by", *login)
	return nil
}

func publishAs(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, runID int64, login, password string) error {
	var a calc.Actor
	var role string
	err := pool.QueryRow(ctx, `SELECT id, full_name, role::text FROM iam.app_user WHERE login = $1 AND active`,
		strings.ToLower(login)).Scan(&a.UserID, &a.FullName, &role)
	if err != nil {
		return fmt.Errorf("foydalanuvchi %q topilmadi", login)
	}
	if !auth.Role(role).Can(auth.PermRunsPublish) {
		return fmt.Errorf("%s (%s) natijani e'lon qilish huquqiga ega emas", login, role)
	}
	if !auth.NewService(pool, cfg.SessionTTL).CheckPassword(ctx, a.UserID, password) {
		return errors.New("imzoni tasdiqlash paroli noto'g'ri")
	}
	a.Role, a.IP = role, "127.0.0.1"
	signer, err := sign.NewMock(ctx, pool)
	if err != nil {
		return err
	}
	return calc.Publish(ctx, pool, signer, runID, a)
}

// demoUsers — har bir rol uchun namoyish foydalanuvchisi.
var demoUsers = []auth.NewUser{
	{Login: "admin", FullName: "Tizim administratori", Role: auth.Admin},
	{Login: "metodolog", FullName: "Metodologik koordinator", Role: auth.Methodologist},
	{Login: "metodolog2", FullName: "Metodologik koordinator (ikkinchi imzo)", Role: auth.Methodologist},
	{Login: "operator", FullName: "Markaziy operator", Role: auth.Operator},
	{Login: "tadqiqotchi", FullName: "Tadqiqotchi", Role: auth.Researcher},
	{Login: "idora", FullName: "Idoraviy foydalanuvchi", Role: auth.Agency},
	{Login: "xorazm", FullName: "Xorazm viloyati hududiy nazoratchisi", Role: auth.Regional, Region: ptr(1733)},
}

var demoOrg = auth.NewOrg{Name: "Namoyish idorasi", Kind: "agency"}

func ptr[T any](v T) *T { return &v }

// cmdDemo namoyish muhitini tayyorlaydi: foydalanuvchilar (parol INDEX_DEMO_PASSWORD yoki
// har biriga tasodifiy), 1.0, 1.1 va 1.2 hisob sikllari va 1.0 ning rasmiy e'loni.
func cmdDemo(ctx context.Context, cfg config.Config, log *slog.Logger, _ []string) error {
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := auth.NewService(pool, cfg.SessionTTL)
	shared := os.Getenv("INDEX_DEMO_PASSWORD")
	if shared != "" {
		if err := auth.CheckPolicy(shared, ""); err != nil {
			return fmt.Errorf("INDEX_DEMO_PASSWORD: %w", err)
		}
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Login\tRol\tParol")
	passwords := map[string]string{}
	for _, u := range demoUsers {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM iam.app_user WHERE login = $1)`, u.Login).Scan(&exists); err != nil {
			return err
		}
		if exists {
			fmt.Fprintf(tw, "%s\t%s\t(mavjud — o'zgartirilmadi)\n", u.Login, u.Role)
			continue
		}
		if u.Role == auth.Agency {
			orgID, err := svc.EnsureOrg(ctx, demoOrg)
			if err != nil {
				return err
			}
			u.OrgID = &orgID
		}
		u.Password = shared
		if u.Password == "" {
			u.Password = randomPassword()
		}
		if _, err := svc.CreateUser(ctx, u, nil, ""); err != nil {
			return fmt.Errorf("%s: %w", u.Login, err)
		}
		passwords[u.Login] = u.Password
		shown := u.Password
		if shared != "" {
			shown = "(INDEX_DEMO_PASSWORD)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", u.Login, u.Role, shown)
	}
	tw.Flush()

	runner := calc.NewRunner(pool, log)
	for _, m := range []string{"1.0", "1.1", "1.2"} {
		var has bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM calc.run WHERE methodology = $1
			AND status IN ('succeeded', 'published'))`, m).Scan(&has); err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := runner.Run(ctx, calc.Request{Methodology: m}); err != nil {
			return fmt.Errorf("hisob %s: %w", m, err)
		}
	}

	var published bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM calc.run WHERE methodology = '1.0' AND status = 'published')`).
		Scan(&published); err != nil {
		return err
	}
	if !published {
		pw, ok := passwords["metodolog"]
		if !ok {
			pw = shared
		}
		if pw == "" {
			fmt.Println("\n1.0 natijasi e'lon qilinmadi: metodolog paroli noma'lum. `indexd publish` dan foydalaning.")
			return nil
		}
		var runID int64
		if err := pool.QueryRow(ctx, `SELECT id FROM calc.run WHERE methodology = '1.0' AND status = 'succeeded'
			ORDER BY id DESC LIMIT 1`).Scan(&runID); err != nil {
			return err
		}
		if err := publishAs(ctx, pool, cfg, runID, "metodolog", pw); err != nil {
			return err
		}
		fmt.Printf("\n1.0 natijasi (sikl %d) metodolog imzosi bilan rasmiy e'lon qilindi.\n", runID)
	}
	if shared == "" && len(passwords) > 0 {
		fmt.Println("\nParollar faqat hozir ko'rsatildi — ularni saqlab qo'ying.")
	}
	return nil
}

// randomPassword siyosatga mos 16 belgili parol.
func randomPassword() string {
	const (
		lower  = "abcdefghijkmnpqrstuvwxyz"
		upper  = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		digits = "23456789"
		symbol = "!#%+=?@"
	)
	pick := func(set string) byte {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		return set[n.Int64()]
	}
	all := lower + upper + digits + symbol
	b := []byte{pick(lower), pick(upper), pick(digits), pick(symbol)}
	for len(b) < 16 {
		b = append(b, pick(all))
	}
	for i := len(b) - 1; i > 0; i-- {
		j, _ := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		b[i], b[j.Int64()] = b[j.Int64()], b[i]
	}
	return string(b)
}
