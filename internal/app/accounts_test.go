package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

const password = "correct horse battery" // 21 characters

func wantKind(t *testing.T, err error, kind core.Kind, message string) {
	t.Helper()
	e, ok := errors.AsType[core.Error](err)
	if !ok || e.Kind != kind || (message != "" && e.Message != message) {
		t.Errorf("error = %v, want kind %v %q", err, kind, message)
	}
}

func TestNewFindsARenamedInstallationUser(t *testing.T) {
	a, store := newApp(t)
	if _, err := a.SignUp(t.Context(), "pavel", password, true); err != nil {
		t.Fatal(err)
	}
	b, err := New(t.Context(), store, core.SourceCLI)
	if err != nil {
		t.Fatal(err)
	}
	if userOf(t, b).ID != userOf(t, a).ID || userOf(t, b).Username != "pavel" {
		t.Errorf("user = %+v, want the renamed %+v", userOf(t, b), userOf(t, a))
	}
}

func TestTwoNewsMakeOneUser(t *testing.T) {
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	apps := make([]*App, 2)
	var wg sync.WaitGroup
	for i := range apps {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if apps[i], err = New(t.Context(), d, core.SourceCLI); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if apps[0] == nil || apps[1] == nil || userOf(t, apps[0]).ID != userOf(t, apps[1]).ID {
		t.Errorf("users differ: %v", apps)
	}
}

func TestNewUsesAnExistingLocalUserWithoutTheRow(t *testing.T) {
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	user := core.NewUser("local", now())
	if err := d.CreateUser(t.Context(), user); err != nil {
		t.Fatal(err)
	}
	a, err := New(t.Context(), d, core.SourceCLI)
	if err != nil || userOf(t, a).ID != user.ID {
		t.Errorf("user = %v, %v, want %v", userOf(t, a), err, user)
	}
}

func TestForUser(t *testing.T) {
	a, _ := newApp(t)
	other := core.NewUser("other", now())
	b := a.ForUser(other)
	if userOf(t, b).ID != other.ID || userOf(t, a).ID == other.ID || b.source != a.source {
		t.Errorf("ForUser = %+v from %+v", userOf(t, b), userOf(t, a))
	}
}

func TestUsernames(t *testing.T) {
	a, _ := newApp(t)
	user, err := a.SignUp(t.Context(), "Pavel-Fokin", password, false)
	if err != nil || user.Username != "pavel-fokin" {
		t.Errorf("sign-up = %+v, %v, want pavel-fokin", user, err)
	}
	for _, name := range []string{"pavel.fokin", "-pavel", "pavel-", "pavel--fokin", "", strings.Repeat("a", 40), "паша"} {
		_, err := a.SignUp(t.Context(), name, password, false)
		wantKind(t, err, core.Invalid, "")
	}
	if _, err := a.SignUp(t.Context(), strings.Repeat("a", 39), password, false); err != nil {
		t.Errorf("39 characters: %v", err)
	}
	for _, name := range []string{"api", "login", "TRASH", "settings", "privacy", "Witt"} {
		_, err := a.SignUp(t.Context(), name, password, false)
		wantKind(t, err, core.Conflict, "That username is taken.")
	}
	_, err = a.SignUp(t.Context(), "PAVEL-fokin", password, false)
	wantKind(t, err, core.Conflict, "That username is taken.")
}

func TestPasswordLength(t *testing.T) {
	a, _ := newApp(t)
	_, err := a.SignUp(t.Context(), "pavel", strings.Repeat("я", 14), false)
	wantKind(t, err, core.Invalid, "The password must have at least 15 characters.")
	if _, err := a.SignUp(t.Context(), "pavel", strings.Repeat("я", 15), false); err != nil {
		t.Errorf("15 characters: %v", err)
	}
	_, err = a.SignUp(t.Context(), "second", strings.Repeat("a", 7)+"\n"+strings.Repeat("a", 8), false)
	wantKind(t, err, core.Invalid, "")
	_, err = a.SignUp(t.Context(), "third", strings.Repeat("a", 5000), false)
	wantKind(t, err, core.Invalid, "")
}

func TestOnlyAFewPasswordsAreHashedAtOnce(t *testing.T) {
	a, _ := newApp(t)
	if _, err := a.SignUp(t.Context(), "pavel", password, false); err != nil {
		t.Fatal(err)
	}
	try := map[string]func(context.Context) error{
		"sign in":           func(ctx context.Context) error { _, err := a.SignIn(ctx, "pavel", password); return err },
		"sign in as no one": func(ctx context.Context) error { _, err := a.SignIn(ctx, "nobody", password); return err },
		"sign up":           func(ctx context.Context) error { _, err := a.SignUp(ctx, "second", password, false); return err },
	}
	for range 4 {
		hashing <- struct{}{}
	}
	// With no place, each waits as long as someone waits for the answer.
	for name, do := range try {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		if err := do(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s with no place: %v, want it to wait", name, err)
		}
		cancel()
	}
	// With no place to wait either, each is refused at once.
	for range cap(waiting) {
		waiting <- struct{}{}
	}
	for name, do := range try {
		if err := do(t.Context()); !errors.Is(err, ErrBusy) {
			t.Errorf("%s with no place to wait: %v, want %v", name, err, ErrBusy)
		}
	}
	for range cap(waiting) {
		<-waiting
	}
	for range 4 {
		<-hashing
	}
	for name, do := range try {
		if err := do(t.Context()); err != nil && !errors.Is(err, ErrBadLogin) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(hashing)+len(waiting) != 0 {
		t.Errorf("%d places are not given back", len(hashing)+len(waiting))
	}
}

func TestHashFormat(t *testing.T) {
	hash, err := hashPassword(password)
	if err != nil || !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Count(hash, "$") != 5 {
		t.Fatalf("hash = %q, %v", hash, err)
	}
	if !verifyPassword(password, hash) || verifyPassword(password+"x", hash) {
		t.Error("verify wrong")
	}
	// Other parameters in the string are read from it.
	other := encodeHash(password, []byte("0123456789abcdef"), 8, 1, 1)
	if !verifyPassword(password, other) || verifyPassword("nope", other) {
		t.Error("verify with other parameters wrong")
	}
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=8,t=1,p=1$!!$!!", "$bcrypt$a$b$c$d"} {
		if verifyPassword(password, bad) {
			t.Errorf("%q verified", bad)
		}
	}
}

func TestClaimKeepsTheUserAndItsNotes(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "mine", "")
	if err != nil {
		t.Fatal(err)
	}
	id := userOf(t, a).ID
	user, err := a.SignUp(t.Context(), "pavel", password, true)
	if err != nil || user.ID != id || user.Username != "pavel" || user.PasswordHash == "" {
		t.Fatalf("claim = %+v, %v", user, err)
	}
	signed, err := a.SignIn(t.Context(), "pavel", password)
	if err != nil || signed.ID != id {
		t.Fatalf("sign-in = %+v, %v", signed, err)
	}
	if got, err := a.ForUser(signed).Read(t.Context(), note.ShortID); err != nil || got.Content != "mine" {
		t.Errorf("note = %v, %v", got, err)
	}
}

func TestClaimMayKeepLocal(t *testing.T) {
	a, _ := newApp(t)
	user, err := a.SignUp(t.Context(), "local", password, true)
	if err != nil || user.ID != userOf(t, a).ID || user.Username != "local" {
		t.Errorf("claim = %+v, %v", user, err)
	}
}

func TestClaimNeedsTheFlag(t *testing.T) {
	a, store := newApp(t)
	user, err := a.SignUp(t.Context(), "pavel", password, false)
	if err != nil || user.ID == userOf(t, a).ID {
		t.Fatalf("sign-up = %+v, %v, want a new user", user, err)
	}
	if got, err := store.Installation(t.Context()); err != nil || got.PasswordHash != "" || got.Username != "local" {
		t.Errorf("installation user = %+v, %v, want unchanged", got, err)
	}
}

func TestSecondClaimMakesANewUser(t *testing.T) {
	a, _ := newApp(t)
	first, err := a.SignUp(t.Context(), "pavel", password, true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.SignUp(t.Context(), "anna", password, true)
	if err != nil || second.ID == first.ID {
		t.Errorf("second = %+v, %v, want a new user", second, err)
	}
	_, err = a.SignUp(t.Context(), "pavel", password, true)
	wantKind(t, err, core.Conflict, "That username is taken.")
}

func TestClaimWithATakenName(t *testing.T) {
	a, store := newApp(t)
	other := core.NewUser("pavel", now())
	if err := store.CreateUser(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	_, err := a.SignUp(t.Context(), "pavel", password, true)
	wantKind(t, err, core.Conflict, "That username is taken.")
	if got, _ := store.Installation(t.Context()); got.PasswordHash != "" {
		t.Error("the installation's user was claimed")
	}
}

func TestSignIn(t *testing.T) {
	a, _ := newApp(t)
	if _, err := a.SignUp(t.Context(), "pavel", password, false); err != nil {
		t.Fatal(err)
	}
	if user, err := a.SignIn(t.Context(), "PAVEL", password); err != nil || user.Username != "pavel" {
		t.Errorf("sign-in = %+v, %v", user, err)
	}
	for name, args := range map[string][2]string{
		"wrong password": {"pavel", "wrong password!!!"},
		"unknown user":   {"nobody", password},
		// The installation's user has no password.
		"no password": {"local", ""},
	} {
		_, err := a.SignIn(t.Context(), args[0], args[1])
		if !errors.Is(err, ErrBadLogin) {
			t.Errorf("%s: error = %v, want ErrBadLogin", name, err)
		}
	}
}

func TestEnvCredentials(t *testing.T) {
	a, _ := newApp(t)
	err := a.ApplyEnvCredentials(t.Context(), "pavel", "short")
	wantKind(t, err, core.Invalid, "")
	if err := a.ApplyEnvCredentials(t.Context(), "Pavel", password); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if user, err := a.SignIn(t.Context(), "pavel", password); err != nil || user.ID != userOf(t, a).ID {
		t.Errorf("sign-in = %+v, %v", user, err)
	}
	if err := a.ApplyEnvCredentials(t.Context(), "other", password+"2"); !errors.Is(err, ErrHasPassword) {
		t.Errorf("second apply: %v, want ErrHasPassword", err)
	}
	if err := a.ApplyEnvCredentials(t.Context(), "other", "short"); !errors.Is(err, ErrHasPassword) {
		t.Errorf("weak password after apply: %v, want ErrHasPassword", err)
	}
	if _, err := a.SignIn(t.Context(), "pavel", password); err != nil {
		t.Errorf("password changed: %v", err)
	}
}
