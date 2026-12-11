package seed

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// DemoPassword signs in every demo account.
const DemoPassword = "saga-demo-2026"

// DemoTOTPSecret is the TOTP seed of every demo account's second factor; demo
// staff get the current code from GET /dev/second-factor.
const DemoTOTPSecret = "saga-demo-totp-secret-2026"

// departments is web/src/mocks/seed/network.ts.
var departments = []sqlc.InsertDepartmentParams{
	{ID: "cardiology", Name: "Cardiology", Head: "Dr. Yacine Haddad", Beds: 64, Floor: "Building B · floor 2"},
	{ID: "emergency", Name: "Emergency", Head: "Dr. Lamia Cherif", Beds: 40, Floor: "Building A · ground floor"},
	{ID: "icu", Name: "Intensive care", Head: "Dr. Nadir Saidi", Beds: 18, Floor: "Building A · floor 3"},
	{ID: "pediatrics", Name: "Pediatrics", Head: "Dr. Selma Boudiaf", Beds: 36, Floor: "Building C · floor 1"},
	{ID: "maternity", Name: "Maternity", Head: "Dr. Houda Benmansour", Beds: 32, Floor: "Building C · floor 2"},
	{ID: "surgery", Name: "Surgery", Head: "Dr. Karim Bensalah", Beds: 44, Floor: "Building B · floor 3"},
	{ID: "oncology", Name: "Oncology", Head: "Dr. Amel Toumi", Beds: 30, Floor: "Building D · floor 1"},
}

type member struct {
	id, name, role, dept, shift string
	lastActiveMin               int
	admin                       bool
}

// staff is web/src/mocks/seed/network.ts; s-haddad is the mock's current user.
var staff = []member{
	{"s-haddad", "Dr. Yacine Haddad", "Attending physician", "cardiology", "on-shift", 0, true},
	{"s-rahmani", "Dr. Sofiane Rahmani", "Attending physician", "cardiology", "on-shift", 4, true},
	{"s-saidi", "Dr. Nadir Saidi", "Attending physician", "icu", "on-shift", 2, false},
	{"s-meziane", "Karim Meziane", "Biomedical engineer", "icu", "on-call", 35, false},
	{"s-ferhat", "Amina Ferhat", "Pharmacist", "cardiology", "on-shift", 12, false},
	{"s-ouali", "Samira Ouali", "Head nurse", "cardiology", "on-shift", 1, false},
	{"s-djebbar", "Rania Djebbar", "Nurse", "cardiology", "on-shift", 6, false},
	{"s-khelifi", "Mehdi Khelifi", "Resident", "cardiology", "on-shift", 9, false},
	{"s-benali", "Leila Benali", "Head of blood bank", "emergency", "on-call", 22, false},
	{"s-cherif", "Dr. Lamia Cherif", "Attending physician", "emergency", "on-shift", 3, false},
	{"s-boudiaf", "Dr. Selma Boudiaf", "Attending physician", "pediatrics", "off", 640, false},
	{"s-benmansour", "Dr. Houda Benmansour", "Attending physician", "maternity", "on-shift", 15, false},
	{"s-bensalah", "Dr. Karim Bensalah", "Attending physician", "surgery", "on-call", 48, false},
	{"s-toumi", "Dr. Amel Toumi", "Attending physician", "oncology", "on-shift", 7, false},
	{"s-mokrani", "Walid Mokrani", "Administrator", "cardiology", "on-shift", 26, true},
	{"s-zerrouki", "Imane Zerrouki", "Nurse", "icu", "on-shift", 5, false},
	{"s-hamdi", "Dr. Riad Hamdi", "Resident", "emergency", "on-shift", 11, false},
	{"s-larbi", "Nesrine Larbi", "Nurse", "pediatrics", "off", 900, false},
}

// titles is the mock's currentUser.title.
var titles = map[string]string{"s-haddad": "Head of Cardiology · Network admin"}

var nonLetters = regexp.MustCompile(`[^a-z]+`)

// Email ports the mock: "Dr. Yacine Haddad" -> yacine.haddad@chu-alger.dz.
func Email(name string) string {
	local := nonLetters.ReplaceAllString(strings.ToLower(strings.TrimPrefix(name, "Dr. ")), ".")
	return strings.Trim(local, ".") + "@chu-alger.dz"
}

// Phone ports the mock's phone formula, which hashes the mock id.
func Phone(id string) string {
	c1, c2, n := int(id[1]), int(id[2]), len(id)
	return fmt.Sprintf("+213 5%d%d %02d %02d %02d", c1*7919%10, n*13%10, c2*104729%100, c1*31%100, n*37%100)
}

// SeedIdentity inserts the departments, one role per staff role, the staff
// with their password, demo TOTP factor and preferences.
func SeedIdentity(ctx context.Context, q *sqlc.Queries, env *Env) error {
	for _, d := range departments {
		if err := q.InsertDepartment(ctx, d); err != nil {
			return err
		}
	}
	roles := map[string]uuid.UUID{}
	for _, m := range staff {
		if _, ok := roles[m.role]; ok {
			continue
		}
		roles[m.role] = env.IDs.New()
		if err := q.InsertRole(ctx, sqlc.InsertRoleParams{ID: roles[m.role], Name: m.role}); err != nil {
			return err
		}
	}
	// ponytail: one hash for every demo account (same password); scrypt per account would add ~1 s per seed.
	hash, err := identity.Scrypt{}.Hash(DemoPassword)
	if err != nil {
		return err
	}
	for _, m := range staff {
		id := env.id(m.id)
		err := q.InsertStaff(ctx, sqlc.InsertStaffParams{
			ID: id, Name: m.name, Title: titles[m.id], Email: Email(m.name), Phone: Phone(m.id), RoleID: roles[m.role],
			DepartmentID: m.dept, Shift: m.shift, NetworkAdmin: m.admin, CreatedAt: env.now,
			LastActiveAt: pgtype.Timestamptz{Time: env.minutesAgo(m.lastActiveMin), Valid: true},
		})
		if err != nil {
			return err
		}
		if err := q.UpsertCredentials(ctx, sqlc.UpsertCredentialsParams{StaffID: id, PasswordHash: hash, PasswordSetAt: env.now}); err != nil {
			return err
		}
		err = q.InsertSecondFactor(ctx, sqlc.InsertSecondFactorParams{
			ID: env.IDs.New(), StaffID: id, Kind: "totp", Label: "Demo authenticator", Secret: []byte(DemoTOTPSecret), CreatedAt: env.now,
		})
		if err != nil {
			return err
		}
		p := identity.DefaultPreferences(id)
		err = q.UpsertPreferences(ctx, sqlc.UpsertPreferencesParams{
			StaffID: id, Locale: p.Locale, NotifyRequests: p.NotifyRequests, NotifyRecords: p.NotifyRecords, Digest: p.Digest, UpdatedAt: env.now,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
