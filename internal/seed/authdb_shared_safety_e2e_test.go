//go:build e2e

// «Ажиллаж байгаа authdb руу шууд холбоход» аюулгүй эсэхийн шалгалт.
//
// Хуурамч (локал, түр) PostgreSQL дээр өөр системүүдийн өгөгдөлтэй sdplatform
// сан үүсгээд, аппын authdb алхмуудыг (up.sql + EnsureAuthDB) ажиллуулж:
//   - байгаа мөр өөрчлөгдөөгүй / устаагүй,
//   - зөвхөн систем 10-д хамаарах мөр нэмэгдсэн,
//   - өөр системийн роль/хэрэглэгчийн эрх нэмэгдээгүй,
//   - давхардал үүсээгүй,
//   - дахин ажиллуулахад юу ч өөрчлөгдөхгүй
// гэдгийг шалгана.
//
// ХАМГААЛАЛТ: зөвхөн localhost, `sim_` угтвартай сан. Алсын сан руу холбогдохгүй.
//
// Ажиллуулах:
//
//	SIM_PG_BASE=postgres://postgres@127.0.0.1:55432 \
//	SIM_FIXTURE=/abs/path/live_fixture.sql \
//	go test -tags e2e ./internal/seed -run TestSim -v -count=1
package seed

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"acquisition_backend/internal/config"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var simSchemas = []string{"sdplatform", "base", "codelists", "audit"}

func simBase(t *testing.T) *url.URL {
	t.Helper()
	raw := os.Getenv("SIM_PG_BASE")
	if raw == "" {
		t.Skip("SIM_PG_BASE тавигдаагүй")
	}
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.Contains(t, []string{"127.0.0.1", "localhost"}, u.Hostname(), "ЗӨВХӨН локал сан")
	return u
}

func simDSN(t *testing.T, db string) string {
	t.Helper()
	require.True(t, strings.HasPrefix(db, "sim_"), "зөвхөн sim_ угтвартай сан")
	u := *simBase(t)
	u.Path = "/" + db
	q := u.Query()
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	return u.String()
}

func simExecFile(t *testing.T, dsn, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	ctx := context.Background()
	c, err := pgx.ConnectConfig(ctx, cfg)
	require.NoError(t, err)
	defer c.Close(ctx)
	_, err = c.Exec(ctx, string(b))
	require.NoError(t, err, path)
}

func simAdmin(t *testing.T) *pgx.Conn {
	t.Helper()
	ctx := context.Background()
	c, err := pgx.Connect(ctx, strings.Replace(simDSN(t, "sim_x"), "/sim_x", "/postgres", 1))
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close(ctx) })
	return c
}

func simCreateDB(t *testing.T, name, template string) {
	t.Helper()
	ctx := context.Background()
	c := simAdmin(t)
	_, _ = c.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %s WITH (FORCE)`, name))
	if template == "" {
		_, err := c.Exec(ctx, fmt.Sprintf(`CREATE DATABASE %s`, name))
		require.NoError(t, err)
		return
	}
	_, err := c.Exec(ctx, fmt.Sprintf(`CREATE DATABASE %s TEMPLATE %s`, name, template))
	require.NoError(t, err)
}

const simUpSQL = "../../migrations/auth/000001_authdb_schema.up.sql"

// simStart — аппын authdb-тэй холбоотой АСАЛТЫН алхам: ensureAuthSchema (up.sql) → EnsureAuthDB.
func simStart(t *testing.T, db string) {
	t.Helper()
	simExecFile(t, simDSN(t, db), simUpSQL)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, simDSN(t, db))
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, NewSeeder(pool).EnsureAuthDB(ctx,
		config.AdminConfig{Username: "admin", Email: "admin@gov.test", Password: "Adm1n!pass"},
		config.FinanceConfig{Username: "finance", Email: "finance@gov.test", Password: "Fin!pass1"}))
}

func simPool(t *testing.T, db string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), simDSN(t, db))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

type simSnap struct {
	rows    map[string]map[string]int // хүснэгт → мөр(json) → тоо
	catalog map[string]string         // функц/trigger/багана/хязгаарлалт/индекс
}

func simTake(t *testing.T, pool *pgxpool.Pool) simSnap {
	t.Helper()
	ctx := context.Background()
	s := simSnap{rows: map[string]map[string]int{}, catalog: map[string]string{}}

	trows, err := pool.Query(ctx, `SELECT table_schema||'.'||table_name FROM information_schema.tables
		WHERE table_schema = ANY($1) AND table_type='BASE TABLE' ORDER BY 1`, simSchemas)
	require.NoError(t, err)
	var tables []string
	for trows.Next() {
		var n string
		require.NoError(t, trows.Scan(&n))
		tables = append(tables, n)
	}
	trows.Close()
	for _, tb := range tables {
		m := map[string]int{}
		rs, err := pool.Query(ctx, fmt.Sprintf(`SELECT to_jsonb(t)::text FROM %s t`, tb))
		require.NoError(t, err, tb)
		for rs.Next() {
			var j string
			require.NoError(t, rs.Scan(&j))
			m[j]++
		}
		rs.Close()
		s.rows[tb] = m
	}

	cat := func(kind, q string) {
		rs, err := pool.Query(ctx, q, simSchemas)
		require.NoError(t, err, kind)
		defer rs.Close()
		for rs.Next() {
			var k, v string
			require.NoError(t, rs.Scan(&k, &v))
			s.catalog[kind+" "+k] = v
		}
	}
	cat("func", `SELECT n.nspname||'.'||p.proname||'('||pg_get_function_identity_arguments(p.oid)||')', pg_get_functiondef(p.oid)
		FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname = ANY($1)`)
	cat("trigger", `SELECT c.oid::regclass::text||'.'||t.tgname, pg_get_triggerdef(t.oid) FROM pg_trigger t
		JOIN pg_class c ON c.oid=t.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace
		WHERE NOT t.tgisinternal AND n.nspname = ANY($1)`)
	cat("column", `SELECT table_schema||'.'||table_name||'.'||column_name,
		data_type||'|'||is_nullable||'|'||COALESCE(column_default,'') FROM information_schema.columns WHERE table_schema = ANY($1)`)
	cat("constraint", `SELECT c.conrelid::regclass::text||'.'||c.conname, pg_get_constraintdef(c.oid) FROM pg_constraint c
		JOIN pg_namespace n ON n.oid=c.connamespace WHERE n.nspname = ANY($1)`)
	cat("index", `SELECT schemaname||'.'||indexname, indexdef FROM pg_indexes WHERE schemaname = ANY($1)`)
	cat("schema", `SELECT nspname, nspname FROM pg_namespace WHERE nspname = ANY($1)`)
	return s
}

type simDiff struct {
	changedOrRemoved map[string][]string
	added            map[string][]string
	catalogChanged   []string
	catalogAdded     []string
}

func simCompare(before, after simSnap) simDiff {
	d := simDiff{changedOrRemoved: map[string][]string{}, added: map[string][]string{}}
	for tb, rows := range before.rows {
		for j, n := range rows {
			if after.rows[tb][j] < n {
				d.changedOrRemoved[tb] = append(d.changedOrRemoved[tb], j)
			}
		}
	}
	for tb, rows := range after.rows {
		for j, n := range rows {
			for i := before.rows[tb][j]; i < n; i++ {
				d.added[tb] = append(d.added[tb], j)
			}
		}
	}
	for k, v := range before.catalog {
		if av, ok := after.catalog[k]; !ok || av != v {
			d.catalogChanged = append(d.catalogChanged, k)
		}
	}
	for k := range after.catalog {
		if _, ok := before.catalog[k]; !ok {
			d.catalogAdded = append(d.catalogAdded, k)
		}
	}
	sort.Strings(d.catalogChanged)
	sort.Strings(d.catalogAdded)
	return d
}

func (d simDiff) logAdded(t *testing.T, title string) {
	t.Helper()
	var tbs []string
	for tb := range d.added {
		tbs = append(tbs, tb)
	}
	sort.Strings(tbs)
	t.Logf("── %s: НЭМЭГДСЭН мөр ──", title)
	if len(tbs) == 0 {
		t.Logf("   (юу ч нэмэгдээгүй)")
	}
	for _, tb := range tbs {
		t.Logf("   %-38s +%d", tb, len(d.added[tb]))
	}
}

func simStrings(t *testing.T, pool *pgxpool.Pool, q string, args ...any) []string {
	t.Helper()
	rs, err := pool.Query(context.Background(), q, args...)
	require.NoError(t, err)
	defer rs.Close()
	var out []string
	for rs.Next() {
		var s string
		require.NoError(t, rs.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rs.Err())
	sort.Strings(out)
	return out
}

func simInts(t *testing.T, pool *pgxpool.Pool, q string, args ...any) map[int]bool {
	t.Helper()
	rs, err := pool.Query(context.Background(), q, args...)
	require.NoError(t, err)
	defer rs.Close()
	out := map[int]bool{}
	for rs.Next() {
		var n int
		require.NoError(t, rs.Scan(&n))
		out[n] = true
	}
	return out
}

// ── Бүх шалгалт нэг дор: «хуучин өгөгдөл» хадгалагдсан эсэх ───────────────────

func simAssertPreserved(t *testing.T, d simDiff) {
	t.Helper()
	for tb, rows := range d.changedOrRemoved {
		// audit.change_log нь зөвхөн append — хуучин мөр өөрчлөгдөх ёсгүй
		assert.Empty(t, rows, "%s: БАЙГАА мөр өөрчлөгдсөн/устсан", tb)
	}
	assert.Empty(t, d.catalogChanged, "бүтэц/функц/trigger/хязгаарлалт ӨӨРЧЛӨГДСӨН")
	assert.Empty(t, d.catalogAdded, "бүтцэд ШИНЭ объект нэмэгдсэн")
}

// Нэмэгдсэн мөр бүр ЗӨВХӨН систем 10-д хамаарах эсэх + өөр системд хүрээгүй эсэх.
func simAssertOnlySystem10(t *testing.T, db string, pre simSnap, preRoleIDs, preUserIDs map[int]bool, d simDiff, allowUsers []string) {
	t.Helper()
	pool := simPool(t, db)

	// HR / хүн / байгууллага / нэмэлт хүснэгт — огт нэмэгдэхгүй
	for _, tb := range []string{"sdplatform.hr_employee", "sdplatform.hr_department", "sdplatform.hr_position",
		"sdplatform.sd_organization", "base.bs_person", "sdplatform.other_system_settings"} {
		assert.Empty(t, d.added[tb], "%s-д нэмэгдэх ёсгүй", tb)
	}

	// Систем: зөвхөн 10
	sys10 := simInts(t, pool, `SELECT system_id FROM sdplatform.sd_system`)
	for tb, rows := range d.added {
		if tb != "sdplatform.sd_system" {
			continue
		}
		assert.Len(t, rows, 1, "зөвхөн system 10")
		assert.True(t, sys10[10])
	}

	// sd_system_role: нэмэгдсэн нь бүгд system 10
	newRoles := simInts(t, pool, `SELECT r.role_id FROM sdplatform.sd_role r JOIN sdplatform.sd_system_role sr ON sr.role_id=r.role_id AND sr.system_id=10`)
	for id := range newRoles {
		_ = id
	}
	allRoles := simInts(t, pool, `SELECT role_id FROM sdplatform.sd_role`)
	for id := range allRoles {
		if !preRoleIDs[id] {
			assert.True(t, newRoles[id], "шинэ роль %d system 10-д холбогдоогүй", id)
		}
	}
	// Өмнө байсан роль бүрийн холбоос НЭМЭГДЭЭГҮЙ (system_role, role_permission, menu_role)
	for id := range preRoleIDs {
		n := simInts(t, pool, `SELECT 1 WHERE EXISTS (SELECT 1 FROM sdplatform.sd_system_role WHERE role_id=$1 AND system_id=10)`, id)
		assert.False(t, n[1], "өөр системийн роль %d system 10-д холбогдсон", id)
	}
	countRows := func(tb string, col string, ids map[int]bool) int {
		c := 0
		for _, j := range d.added[tb] {
			for id := range ids {
				if strings.Contains(j, fmt.Sprintf(`"%s": %d,`, col, id)) || strings.Contains(j, fmt.Sprintf(`"%s": %d}`, col, id)) {
					c++
				}
			}
		}
		return c
	}
	assert.Zero(t, countRows("sdplatform.sd_role_permission", "role_id", preRoleIDs), "өөр системийн ролийн ЭРХ нэмэгдсэн")
	assert.Zero(t, countRows("sdplatform.sd_menu_role", "role_id", preRoleIDs), "өөр системийн ролийн ЦЭС нэмэгдсэн")
	assert.Zero(t, countRows("sdplatform.sd_user_role", "role_id", preRoleIDs), "өөр системийн ролийг хэрэглэгчид олгосон")
	assert.Zero(t, countRows("sdplatform.sd_user_role", "user_id", preUserIDs), "ӨМНӨ байсан хэрэглэгчид роль нэмэгдсэн")

	// Шинэ хэрэглэгч — зөвхөн зөвшөөрсөн нэрс
	var addedUsers []string
	for _, j := range d.added["sdplatform.sd_user"] {
		for _, name := range []string{"admin", "finance"} {
			if strings.Contains(j, fmt.Sprintf(`"username": "%s"`, name)) {
				addedUsers = append(addedUsers, name)
			}
		}
	}
	sort.Strings(addedUsers)
	assert.Equal(t, allowUsers, addedUsers, "нэмэгдсэн хэрэглэгч")
	assert.Len(t, d.added["sdplatform.sd_user"], len(allowUsers))

	// Шинэ цэс/маягт зөвхөн манай кодууд
	menuCodes := map[string]bool{}
	for _, c := range system10MenuCodes() {
		menuCodes[c] = true
	}
	for _, tb := range []string{"sdplatform.sd_menu", "sdplatform.sd_form"} {
		for _, j := range d.added[tb] {
			ok := false
			for c := range menuCodes {
				if strings.Contains(j, `"code": "`+c+`"`) {
					ok = true
				}
			}
			assert.True(t, ok, "%s: манайх биш мөр нэмэгдсэн: %s", tb, j)
		}
	}
	// Шинэ эрхийн үйлдэл зөвхөн манай жагсаалтаас
	actions := map[string]bool{}
	for _, k := range defaultPermissions {
		_, a := splitKey(k)
		actions[a] = true
	}
	for _, j := range d.added["sdplatform.sd_permission"] {
		ok := false
		for a := range actions {
			if strings.Contains(j, `"name": "`+a+`"`) {
				ok = true
			}
		}
		assert.True(t, ok, "манайх биш эрхийн үйлдэл нэмэгдсэн: %s", j)
	}
}

func splitKey(k string) (string, string) {
	i := strings.Index(k, ":")
	if i < 0 {
		return k, ""
	}
	return k[:i], k[i+1:]
}

// Давхардал: манай ролиуд/цэс/маягт/холбоос тус бүр яг нэг.
func simAssertNoDuplicates(t *testing.T, db string) {
	t.Helper()
	pool := simPool(t, db)
	q := func(msg, sql string) {
		got := simStrings(t, pool, sql)
		assert.Empty(t, got, msg)
	}
	q("system 10-д ижил нэртэй роль давхардсан", `
		SELECT r.name FROM sdplatform.sd_role r JOIN sdplatform.sd_system_role sr ON sr.role_id=r.role_id AND sr.system_id=10
		GROUP BY r.name HAVING count(*)>1`)
	q("sd_system_role давхардсан", `SELECT role_id::text FROM sdplatform.sd_system_role WHERE system_id=10 GROUP BY role_id HAVING count(*)>1`)
	q("sd_menu code давхардсан", `SELECT code FROM sdplatform.sd_menu GROUP BY code HAVING count(*)>1`)
	q("sd_form code давхардсан", `SELECT code FROM sdplatform.sd_form GROUP BY code HAVING count(*)>1`)
	q("sd_menu_form давхардсан", `SELECT form_code||'/'||menu_code FROM sdplatform.sd_menu_form GROUP BY form_code,menu_code HAVING count(*)>1`)
	q("sd_form_permission давхардсан", `SELECT form_code||'/'||permission_code FROM sdplatform.sd_form_permission GROUP BY form_code,permission_code HAVING count(*)>1`)
	q("sd_role_permission давхардсан", `SELECT role_id||'/'||permission_id||'/'||COALESCE(menu_id,0) FROM sdplatform.sd_role_permission GROUP BY role_id,permission_id,menu_id HAVING count(*)>1`)
	q("sd_menu_role давхардсан", `SELECT menu_id||'/'||role_id FROM sdplatform.sd_menu_role GROUP BY menu_id,role_id HAVING count(*)>1`)
	q("sd_user username давхардсан", `SELECT lower(username) FROM sdplatform.sd_user WHERE deleted_at IS NULL GROUP BY 1 HAVING count(*)>1`)
	q("cl_person_type description давхардсан", `SELECT description FROM codelists.cl_person_type GROUP BY 1 HAVING count(*)>1`)
}

func simIDs(t *testing.T, db string) (roles, users map[int]bool) {
	pool := simPool(t, db)
	return simInts(t, pool, `SELECT role_id FROM sdplatform.sd_role r WHERE NOT EXISTS (SELECT 1 FROM sdplatform.sd_system_role sr WHERE sr.role_id=r.role_id AND sr.system_id=10)`), simInts(t, pool, `SELECT user_id FROM sdplatform.sd_user`)
}

func TestSim_Setup(t *testing.T) {
	fixture := os.Getenv("SIM_FIXTURE")
	if fixture == "" {
		t.Skip("SIM_FIXTURE тавигдаагүй")
	}
	simCreateDB(t, "sim_live_template", "")
	simExecFile(t, simDSN(t, "sim_live_template"), simUpSQL) // «өөр системийн» бүтэц
	simExecFile(t, simDSN(t, "sim_live_template"), fixture)
}

// S1: ажиллаж байгаа сан, 'admin' нэр өөр системийн хэрэглэгчид эзлэгдсэн.
func TestSim_S1_LiveDB_AdminNameTaken(t *testing.T) {
	simBase(t)
	const db = "sim_s1"
	simCreateDB(t, db, "sim_live_template")
	pool := simPool(t, db)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO sdplatform.sd_user (username,email,"password",firstname,is_active) VALUES ('admin','a@k.test','$2a$x','Кадастр admin',true);
		INSERT INTO sdplatform.sd_user_role (user_id,role_id)
		 SELECT u.user_id,(SELECT role_id FROM sdplatform.sd_role WHERE "name"='admin' AND code='A100') FROM sdplatform.sd_user u WHERE username='admin'`)
	require.NoError(t, err)
	preRoles, preUsers := simIDs(t, db)
	before := simTake(t, pool)

	simStart(t, db)
	after := simTake(t, pool)
	d := simCompare(before, after)
	d.logAdded(t, "S1")
	simAssertPreserved(t, d)
	simAssertOnlySystem10(t, db, before, preRoles, preUsers, d, nil)
	simAssertNoDuplicates(t, db)

	// Ролиуд: 5 системийн + 2 гадаад, бүгд system 10-д, яг нэг
	assert.Len(t, simStrings(t, pool, `SELECT r.name FROM sdplatform.sd_role r JOIN sdplatform.sd_system_role sr ON sr.role_id=r.role_id AND sr.system_id=10`), 7)
	// A100 код эзлэгдсэн тул манай admin ролийн код NULL (өөр системийнхийг булаагаагүй)
	assert.Equal(t, []string{"Кадастр админ"}, simStrings(t, pool, `SELECT description FROM sdplatform.sd_role WHERE code='A100'`))
	// Системийн админ ҮҮССЭНГҮЙ (нэр эзлэгдсэн) — энэ нь мэдэгдэж буй зан төлөв
	t.Logf("ТЭМДЭГЛЭЛ: 'admin' нэр өөр хэрэглэгчид эзлэгдсэн үед системийн админ үүсэхгүй (ERROR лог) → .env-д өөр ADMIN_USERNAME хэрэгтэй")

	// Дахин асаахад бүрэн хөдөлгөөнгүй
	simStart(t, db)
	d2 := simCompare(after, simTake(t, pool))
	d2.logAdded(t, "S1 дахин асаалт")
	assert.Empty(t, d2.added, "2 дахь асалт ЮУ Ч нэмэх ёсгүй")
	simAssertPreserved(t, d2)
}

// S2: ажиллаж байгаа сан, 'admin' нэр чөлөөтэй → админ үүснэ, санхүүгийн хэрэглэгч ҮҮСЭХГҮЙ.
func TestSim_S2_LiveDB_AdminCreated(t *testing.T) {
	simBase(t)
	const db = "sim_s2"
	simCreateDB(t, db, "sim_live_template")
	pool := simPool(t, db)
	preRoles, preUsers := simIDs(t, db)
	before := simTake(t, pool)

	simStart(t, db)
	after := simTake(t, pool)
	d := simCompare(before, after)
	d.logAdded(t, "S2")
	simAssertPreserved(t, d)
	simAssertOnlySystem10(t, db, before, preRoles, preUsers, d, []string{"admin"})
	simAssertNoDuplicates(t, db)

	// Шинэ admin нь ЗӨВХӨН system 10-ийн admin роль
	assert.Equal(t, []string{"admin"}, simStrings(t, pool, `
		SELECT r.name FROM sdplatform.sd_user u JOIN sdplatform.sd_user_role ur ON ur.user_id=u.user_id
		JOIN sdplatform.sd_role r ON r.role_id=ur.role_id JOIN sdplatform.sd_system_role sr ON sr.role_id=r.role_id AND sr.system_id=10
		WHERE u.username='admin'`))
	// Өмнөх бусад системийн хэрэглэгчид system 10-д нэвтрэх эрхгүй хэвээр
	assert.Empty(t, simStrings(t, pool, `
		SELECT u.username FROM sdplatform.sd_user u JOIN sdplatform.sd_user_role ur ON ur.user_id=u.user_id
		JOIN sdplatform.sd_system_role sr ON sr.role_id=ur.role_id AND sr.system_id=10 WHERE u.username <> 'admin'`))
	// cl_person_type: код 20 нэмэгдэхгүй (тайлбар нь 15-тай давхцана), бусад дутуу нь нэмэгдэнэ
	codes := simStrings(t, pool, `SELECT code::text FROM codelists.cl_person_type`)
	assert.NotContains(t, codes, "20", "тайлбар нь өөр кодоор бүртгэлтэй → алгасна")
	// cl_legal_entity_type: хоосон биш → ХӨНДӨГДӨӨГҮЙ
	assert.Empty(t, d.added["codelists.cl_legal_entity_type"])

	simStart(t, db)
	d2 := simCompare(after, simTake(t, pool))
	assert.Empty(t, d2.added, "2 дахь асалт ЮУ Ч нэмэх ёсгүй")
	simAssertPreserved(t, d2)
}

// S3: хоосон (шинэ) сан — бүрэн суулт; дахин асаахад хөдөлгөөнгүй.
func TestSim_S3_EmptyDB_FreshInstall(t *testing.T) {
	simBase(t)
	const db = "sim_s3"
	simCreateDB(t, db, "")
	simStart(t, db)
	pool := simPool(t, db)
	assert.Len(t, simStrings(t, pool, `SELECT username FROM sdplatform.sd_user`), 2, "admin + finance")
	assert.Len(t, simStrings(t, pool, `SELECT code::text FROM codelists.cl_person_type`), 10)
	assert.Len(t, simStrings(t, pool, `SELECT id::text FROM codelists.cl_legal_entity_type`), 7)
	simAssertNoDuplicates(t, db)

	before := simTake(t, pool)
	simStart(t, db)
	d := simCompare(before, simTake(t, pool))
	assert.Empty(t, d.added)
	simAssertPreserved(t, d)
}

// S4: админ UI-аас тохируулга хийсэн (эрх хассан, роль устгасан) → дахин асаахад БУЦААХГҮЙ,
// гэхдээ устсан цэс/ролийг л дутуу гэж нөхнө; бусад өөр системийн мөр хөндөгдөхгүй.
func TestSim_S4_AdminTuning_NotReverted(t *testing.T) {
	simBase(t)
	const db = "sim_s4"
	simCreateDB(t, db, "sim_live_template")
	simStart(t, db)
	pool := simPool(t, db)
	ctx := context.Background()

	// Админ: employee ролоос decision:read хасав, senior_specialist-д цэсийн холбоос устгав
	_, err := pool.Exec(ctx, `
		DELETE FROM sdplatform.sd_role_permission rp USING sdplatform.sd_role r, sdplatform.sd_menu m
		 WHERE rp.role_id=r.role_id AND r.name='employee' AND rp.menu_id=m.menu_id AND m.code='A010103';
		DELETE FROM sdplatform.sd_menu_role mr USING sdplatform.sd_role r
		 WHERE mr.role_id=r.role_id AND r.name='senior_specialist';
		UPDATE sdplatform.sd_role SET description='Миний тохируулсан' WHERE name='department_head';
		UPDATE sdplatform.sd_menu SET "name"='Миний нэр' WHERE code='A010101'`)
	require.NoError(t, err)
	before := simTake(t, pool)

	simStart(t, db)
	d := simCompare(before, simTake(t, pool))
	d.logAdded(t, "S4 админ тохируулсны дараа дахин асаалт")
	assert.Empty(t, d.added, "тохируулсан зүйлийг буцаах/давхарлах ёсгүй")
	simAssertPreserved(t, d)
}

// S5: систем 10 хагас суусан (хуучин хувилбар) — дутуу хэсгийг л нөхнө, байгаа мөр өөрчлөгдөхгүй.
func TestSim_S5_PartialInstall_FillsOnlyMissing(t *testing.T) {
	simBase(t)
	const db = "sim_s5"
	simCreateDB(t, db, "sim_live_template")
	simStart(t, db)
	pool := simPool(t, db)
	ctx := context.Background()
	// Хоёр роль, нэг цэс (ба түүний маягт) дутуу болгоно
	_, err := pool.Exec(ctx, `
		DELETE FROM sdplatform.sd_role WHERE name IN ('decision_registration','compensation_mika')
		  AND role_id IN (SELECT role_id FROM sdplatform.sd_system_role WHERE system_id=10);
		DELETE FROM sdplatform.sd_menu WHERE code='A010109'`)
	require.NoError(t, err)
	preRoles, preUsers := simIDs(t, db)
	before := simTake(t, pool)

	simStart(t, db)
	after := simTake(t, pool)
	d := simCompare(before, after)
	d.logAdded(t, "S5 дутууг нөхөх")
	simAssertPreserved(t, d)
	simAssertOnlySystem10(t, db, before, preRoles, preUsers, d, nil)
	simAssertNoDuplicates(t, db)
	assert.Len(t, simStrings(t, pool, `SELECT r.name FROM sdplatform.sd_role r JOIN sdplatform.sd_system_role sr ON sr.role_id=r.role_id AND sr.system_id=10`), 7)
}

// S6: өөр систем манай кодтой цэс/маягтыг (A010104) аль хэдийн эзэлсэн — ЭНЭ тохиолдлыг ажиглана.
func TestSim_S6_ForeignMenuCodeCollision(t *testing.T) {
	simBase(t)
	const db = "sim_s6"
	simCreateDB(t, db, "sim_live_template")
	pool := simPool(t, db)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO sdplatform.sd_menu (code,"name",menu_url,sort_order) VALUES ('A010104','Өөр системийн цэс','/other',9);
		INSERT INTO sdplatform.sd_form (form_name,code) VALUES ('other_form','A010104');
		INSERT INTO sdplatform.sd_role_permission (role_id,permission_id,menu_id)
		 SELECT (SELECT role_id FROM sdplatform.sd_role WHERE name='viewer' LIMIT 1),
		        (SELECT min(permission_id) FROM sdplatform.sd_permission WHERE name='read'),
		        (SELECT menu_id FROM sdplatform.sd_menu WHERE code='A010104')`)
	require.NoError(t, err)
	preRoles, preUsers := simIDs(t, db)
	before := simTake(t, pool)

	simStart(t, db)
	d := simCompare(before, simTake(t, pool))
	d.logAdded(t, "S6 код давхцал")
	simAssertPreserved(t, d)
	simAssertOnlySystem10(t, db, before, preRoles, preUsers, d, []string{"admin"})
	simAssertNoDuplicates(t, db)
	// Өөр системийн цэсний нэр/URL хэвээр
	assert.Equal(t, []string{"Өөр системийн цэс|/other"}, simStrings(t, pool, `SELECT "name"||'|'||menu_url FROM sdplatform.sd_menu WHERE code='A010104'`))
}
