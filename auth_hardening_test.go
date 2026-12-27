package filago_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	dbschema "go.laravel.com/schema"
	"go.laravel.com/webtest"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/security"
)

type verifiedUser struct {
	ID              int64      `db:"id"`
	Name            string     `db:"name"`
	Email           string     `db:"email"`
	Password        string     `db:"password"`
	RememberToken   *string    `db:"remember_token"`
	EmailVerifiedAt *time.Time `db:"email_verified_at"`
}

func (verifiedUser) TableName() string                             { return "users" }
func (u verifiedUser) FilagoID() string                            { return strconv.FormatInt(u.ID, 10) }
func (u verifiedUser) FilagoName() string                          { return u.Name }
func (u verifiedUser) FilagoAvatarURL() *string                    { return nil }
func (u verifiedUser) CanAccessPanel(context.Context, string) bool { return true }

const verifiedUserPassword = "supersecret123"

// newAuthClient returns a client for an application with panels, and with one user that has
// a verified email address.
func newAuthClient(t *testing.T, panels ...*filago.Panel) *laraveltest.Client {
	t.Helper()
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"
	client := laraveltest.New(t, laravel.Options{
		Config:  cfg,
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{
			Name: "0001_create_users_table",
			Run: func(ctx context.Context) error {
				return dbschema.Create(ctx, "users", func(t *dbschema.Blueprint) {
					t.ID()
					t.String("name")
					t.String("email").Unique()
					t.String("password")
					t.String("remember_token").Nullable()
					t.Timestamp("email_verified_at").Nullable()
				})
			},
		}},
		Packages: []laravel.Package{filago.Package(panels...).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[verifiedUser]{})
			m.Web.Append(inertia.Middleware{})
		},
	}, laraveltest.RefreshDatabase)

	hashed, err := hash.Make(client.Context(), verifiedUserPassword)
	if err != nil {
		t.Fatalf("hash.Make: %v", err)
	}
	verifiedAt := time.Now()
	user := verifiedUser{Name: "Grace", Email: "grace@example.com", Password: hashed, EmailVerifiedAt: &verifiedAt}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatalf("model.Create: %v", err)
	}
	return client
}

func login(client *laraveltest.Client, panel string) *webtest.Response {
	return client.PostJSON("/"+panel+"/login", filago.LoginInput{Email: "grace@example.com", Password: verifiedUserPassword}).AssertOK()
}

func TestChangedEmailMustBeVerifiedAgain(t *testing.T) {
	var sentTo string
	panel := filago.NewPanel("admin").SetPath("/admin").Login().Profile().EmailVerification()
	filago.WithLaravelAuth(panel, filago.LaravelAuthConfig[verifiedUser]{
		SendVerificationLink: func(_ context.Context, u *verifiedUser, _ string) error {
			sentTo = u.Email
			return nil
		},
	})
	client := newAuthClient(t, panel)
	login(client, "admin")
	page := client.WithHeader("X-Inertia", "true")
	page.Get("/admin").AssertOK()

	// A new name keeps the verification.
	client.PutJSON("/admin/profile", filago.ProfileInput{Name: "Grace H", Email: "grace@example.com"}).AssertOK()
	page.Get("/admin").AssertOK()

	client.PutJSON("/admin/profile", filago.ProfileInput{Name: "Grace H", Email: "new@example.com"}).AssertOK()
	page.Get("/admin").AssertProp("mode", "verify_email")
	if sentTo != "new@example.com" {
		t.Fatalf("expected a verification link for the new address, got %q", sentTo)
	}
}

func TestEmailedLinksOpenThePagesOfThePanel(t *testing.T) {
	links := make(map[string]string)
	newPanel := func(id string) *filago.Panel {
		panel := filago.NewPanel(id).SetPath("/" + id).Login().Profile().PasswordReset().EmailVerification()
		return filago.WithLaravelAuth(panel, filago.LaravelAuthConfig[verifiedUser]{
			SendResetLink: func(_ context.Context, _ *verifiedUser, link string) error {
				links["reset"] = link
				return nil
			},
			SendVerificationLink: func(_ context.Context, _ *verifiedUser, link string) error {
				links["verify"] = link
				return nil
			},
		})
	}
	client := newAuthClient(t, newPanel("admin"), newPanel("staff"))

	client.PostJSON("/staff/password-reset", map[string]any{"email": "grace@example.com"}).AssertOK()
	reset, err := url.Parse(links["reset"])
	if err != nil || !strings.HasPrefix(reset.Path, "/staff/password-reset/") {
		t.Fatalf("expected a link to the reset page of the staff panel, got %q", links["reset"])
	}
	client.PostJSON(reset.Path, filago.ResetPasswordInput{
		Email: reset.Query().Get("email"), Password: "newpassword1", PasswordConfirmation: "newpassword1",
	}).AssertOK()
	client.PostJSON("/staff/login", filago.LoginInput{Email: "grace@example.com", Password: "newpassword1"}).AssertOK()

	client.PutJSON("/staff/profile", filago.ProfileInput{Name: "Grace", Email: "new@example.com"}).AssertOK()
	verify, err := url.Parse(links["verify"])
	if err != nil || !strings.HasPrefix(verify.Path, "/staff/email/verify/") {
		t.Fatalf("expected a link to the staff panel, got %q", links["verify"])
	}
	client.GetJSON(verify.RequestURI()).AssertOK()
	client.WithHeader("X-Inertia", "true").Get("/staff").AssertOK()
}

func TestMFAEnrollmentIgnoresTheSecretOfTheClient(t *testing.T) {
	panel := filago.NewPanel("admin").SetPath("/admin").Login().Profile().MFA()
	filago.WithLaravelAuth(panel, filago.LaravelAuthConfig[verifiedUser]{MFAStore: filago.NewMemoryMFAStore()})
	client := newAuthClient(t, panel)
	login(client, "admin")

	secret := security.GenerateTOTPSecret()
	code, err := security.GenerateTOTP(secret, time.Now(), security.TOTPConfig{})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	enroll := map[string]any{"secret": secret, "code": code}
	client.PostJSON("/admin/profile/mfa/enable", enroll).AssertUnprocessable()
	setup := client.PostJSON("/admin/profile/mfa/setup", nil).AssertOK().JSON[filago.TOTPSetup]()
	client.PostJSON("/admin/profile/mfa/enable", enroll).AssertUnprocessable()

	code, err = security.GenerateTOTP(setup.Secret, time.Now(), security.TOTPConfig{})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	client.PostJSON("/admin/profile/mfa/enable", map[string]any{"code": code}).AssertOK()
	// A new setup would replace the second factor without the password.
	client.PostJSON("/admin/profile/mfa/setup", nil).AssertForbidden()
}

func TestTOTPCodeWorksOnceAcrossServers(t *testing.T) {
	secret := security.GenerateTOTPSecret()
	store := filago.NewMemoryMFAStore()
	if err := store.SaveMFA(t.Context(), "1", filago.MFARecord{TOTPSecret: secret, Enabled: true, Required: true}); err != nil {
		t.Fatalf("SaveMFA: %v", err)
	}
	// Each panel has its own provider, as two servers would.
	newPanel := func(id string) *filago.Panel {
		panel := filago.NewPanel(id).SetPath("/" + id).Login().Profile().MFA()
		return filago.WithLaravelAuth(panel, filago.LaravelAuthConfig[verifiedUser]{MFAStore: store})
	}
	client := newAuthClient(t, newPanel("admin"), newPanel("staff"))
	login(client, "admin")

	code, err := security.GenerateTOTP(secret, time.Now(), security.TOTPConfig{})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	client.PostJSON("/admin/mfa", map[string]any{"code": code}).AssertOK()
	client.PostJSON("/staff/mfa", map[string]any{"code": code}).AssertUnprocessable()

	// The requirement for this user stays after they turn MFA off.
	client.DeleteJSON("/admin/profile/mfa", map[string]any{"password": verifiedUserPassword}).AssertOK()
	rec, err := store.LoadMFA(t.Context(), "1")
	if err != nil || rec.Enabled || !rec.Required {
		t.Fatalf("expected a disabled record that is still required, got %+v err=%v", rec, err)
	}
}

func TestPasswordFormsLimitAttemptsAndNeedConfirmation(t *testing.T) {
	panel := filago.NewPanel("admin").SetPath("/admin").Login().PasswordReset().Profile()
	filago.WithLaravelAuth[verifiedUser](panel)
	client := newAuthClient(t, panel)

	reset := filago.ResetPasswordInput{Email: "grace@example.com", Password: "newpassword1"}
	client.PostJSON("/admin/password-reset/guess", reset).AssertUnprocessable().
		AssertJSONPath("errors.password_confirmation.0", "Password confirmation does not match.")
	reset.PasswordConfirmation = reset.Password
	for range 5 {
		client.PostJSON("/admin/password-reset/guess", reset).AssertUnprocessable()
	}
	client.PostJSON("/admin/password-reset/guess", reset).AssertStatus(http.StatusTooManyRequests)

	login(client, "admin")
	change := filago.PasswordUpdateInput{CurrentPassword: "guess", Password: "newpassword1", PasswordConfirmation: "newpassword1"}
	for range 5 {
		client.PutJSON("/admin/profile/password", change).AssertUnprocessable()
	}
	client.PutJSON("/admin/profile/password", change).AssertStatus(http.StatusTooManyRequests)
}

func TestSignInReturnsToTheRequestedPage(t *testing.T) {
	panel := filago.NewPanel("admin").SetPath("/admin").Login().Profile()
	filago.WithLaravelAuth[verifiedUser](panel)
	client := newAuthClient(t, panel).WithoutRedirects()

	client.Get("/admin/profile?tab=password").AssertRedirect("/admin/login")
	login(client, "admin").AssertJSONPath("redirect_url", "http://example.com/admin/profile?tab=password")
	client.Get("/admin/login").AssertRedirect("/admin")
	login(client, "admin").AssertJSONPath("redirect_url", "/admin")
}

func TestAuthFeaturesNeedAProviderAndAnMFAStore(t *testing.T) {
	if err := filago.NewPanel("admin").Login().Boot(); !errors.Is(err, filago.ErrAuthProviderRequired) {
		t.Errorf("Login without a provider: err = %v", err)
	}
	if err := filago.WithLaravelAuth[verifiedUser](filago.NewPanel("admin").MFA()).Boot(); !errors.Is(err, filago.ErrMFAStoreRequired) {
		t.Errorf("MFA without a store: err = %v", err)
	}
}
