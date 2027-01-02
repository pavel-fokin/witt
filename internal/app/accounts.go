package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/pavel-fokin/witt/internal/core"
)

const (
	// The parameters OWASP gives for argon2id. They are stored in each hash, so
	// they can change and old hashes still verify.
	argonMemory  = 19456 // KiB
	argonTime    = 2
	argonThreads = 1
	argonSaltLen = 16
	argonKeyLen  = 32

	minPasswordLength = 15
	// MaxFormSize is the size of a sign-in or sign-up form, which the password
	// must fit in and the server reads no more of.
	MaxFormSize = 4096
)

// reserved are the names of paths of the server and the page, a few kept for
// later, and those that would seem to speak for witt. A person who asks for one
// is told it is taken.
var reserved = map[string]bool{
	"login": true, "signup": true, "logout": true, "api": true, "mcp": true, "oauth": true, "assets": true,
	"trash": true, "tags": true, "shared": true, "invite": true, "notes": true, "new": true, "settings": true, "admin": true,
	"help": true, "about": true, "privacy": true, "terms": true, "pricing": true, "docs": true, "blog": true,
	"download": true, "account": true,
	"witt": true, "support": true, "security": true, "root": true, "system": true,
}

var validUsername = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ErrBadLogin is what SignIn returns for an unknown username, a wrong password
// and a user without a password, so that it does not tell which.
var ErrBadLogin = core.Errorf(core.Invalid, "Username or password is incorrect.")

// NormalizeUsername returns the username as it is stored, in lowercase, or an
// error that says what is wrong with it. A reserved name is a conflict, as if
// another account had it.
func NormalizeUsername(name string) (string, error) {
	name = strings.ToLower(name)
	if len(name) > 39 || !validUsername.MatchString(name) {
		return "", core.Errorf(core.Invalid, "A username has 1 to 39 letters, digits or hyphens, and does not start or end with a hyphen or have two in a row.")
	}
	if reserved[name] {
		return "", errUsernameTaken()
	}
	return name, nil
}

func errUsernameTaken() error { return core.Errorf(core.Conflict, "That username is taken.") }

// checkPassword says why a password is not acceptable for a new account.
func checkPassword(username, password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength || strings.TrimSpace(password) == "" {
		return core.Errorf(core.Invalid, "The password must have at least %d characters.", minPasswordLength)
	}
	form := url.Values{"username": {username}, "password": {password}}
	if strings.ContainsAny(password, "\r\n") || len(form.Encode()) > MaxFormSize {
		return core.Errorf(core.Invalid, "The password must be on one line and fit in 4 KB.")
	}
	return nil
}

// hashing has a place for each password that is hashed at the same time. One
// takes argonMemory, and anyone can send a sign-in, so without a limit many at
// once would take all the memory of the server.
var hashing = make(chan struct{}, 4)

// waiting has a place for each request that waits for one in hashing. With all
// of them waiting, the last waits about a second.
var waiting = make(chan struct{}, 100)

// ErrBusy is what SignIn and SignUp return when too many others wait already.
var ErrBusy = errors.New("too many passwords wait to be hashed")

// waitToHash waits for a place, which the caller then gives back with
// <-hashing, or for the end of a request that nobody waits for any more. It
// returns ErrBusy at once if there is no place to wait either.
func waitToHash(ctx context.Context) error {
	select {
	case waiting <- struct{}{}:
		defer func() { <-waiting }()
	default:
		return ErrBusy
	}
	select {
	case hashing <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// hashPassword returns the password as an argon2id hash in the PHC string
// format, with a new random salt.
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return encodeHash(password, salt, argonMemory, argonTime, argonThreads), nil
}

func encodeHash(password string, salt []byte, memory, time uint32, threads uint8) string {
	key := argon2.IDKey([]byte(password), salt, time, memory, threads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, time, threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// verifyPassword reports whether the password is the one the PHC string hashes.
// A string it cannot read matches nothing.
func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false
	}
	var version int
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is checked when the username is unknown, so that the time of a
// sign-in does not tell which usernames exist.
var dummyHash = sync.OnceValue(func() string {
	return encodeHash("no one has this password", make([]byte, argonSaltLen), argonMemory, argonTime, argonThreads)
})

// SignUp makes an account with the username and password, and returns it. If
// claim is true and the installation's user has no password, that user gets
// the username and password instead, and keeps its notes. The caller decides
// whether a claim is allowed.
func (a *App) SignUp(ctx context.Context, username, password string, claim bool) (core.User, error) {
	username, hash, err := checkCredentials(ctx, username, password)
	if err != nil {
		return core.User{}, err
	}
	var user core.User
	err = a.store.InTx(ctx, func(s core.Store) error {
		var err error
		if claim {
			user, err = setCredentials(ctx, s, username, hash)
			if !errors.Is(err, ErrHasPassword) {
				return err
			}
		}
		if _, err := s.User(ctx, username); err == nil {
			return errUsernameTaken()
		} else if !errors.Is(err, core.ErrNotFound) {
			return err
		}
		user = core.NewUser(username, now())
		user.PasswordHash = hash
		return s.CreateUser(ctx, user)
	})
	if err != nil {
		return core.User{}, err
	}
	return user, nil
}

// checkCredentials normalizes the username and hashes the password, or says
// why they are not acceptable.
func checkCredentials(ctx context.Context, username, password string) (name, hash string, err error) {
	if name, err = NormalizeUsername(username); err != nil {
		return "", "", err
	}
	if err = checkPassword(name, password); err != nil {
		return "", "", err
	}
	if err = waitToHash(ctx); err != nil {
		return "", "", err
	}
	defer func() { <-hashing }()
	hash, err = hashPassword(password)
	return name, hash, err
}

// ErrHasPassword is what setCredentials and ApplyEnvCredentials return when the
// installation's user already has a password.
var ErrHasPassword = errors.New("the installation's user has a password")

// setCredentials gives the installation's user the username and hash, if it
// has no password yet, and otherwise returns ErrHasPassword. No other user may
// have the username.
func setCredentials(ctx context.Context, s core.Store, username, hash string) (core.User, error) {
	user, err := s.Installation(ctx)
	if err != nil {
		return core.User{}, err
	}
	if user.PasswordHash != "" {
		return core.User{}, ErrHasPassword
	}
	other, err := s.User(ctx, username)
	if err == nil && other.ID != user.ID {
		return core.User{}, errUsernameTaken()
	} else if err != nil && !errors.Is(err, core.ErrNotFound) {
		return core.User{}, err
	}
	if err := s.SetCredentials(ctx, user.ID, username, hash); err != nil {
		return core.User{}, err
	}
	user.Username, user.PasswordHash = username, hash
	return user, nil
}

// SignIn returns the user who has the username and password. Whatever is
// wrong, it returns ErrBadLogin.
func (a *App) SignIn(ctx context.Context, username, password string) (core.User, error) {
	user, err := a.store.User(ctx, strings.ToLower(username))
	if errors.Is(err, core.ErrNotFound) {
		user = core.User{} // which has no password either
	} else if err != nil {
		return core.User{}, err
	}
	if err := waitToHash(ctx); err != nil {
		return core.User{}, err
	}
	defer func() { <-hashing }()
	hash := user.PasswordHash
	if hash == "" {
		hash = dummyHash()
	}
	if !verifyPassword(password, hash) || user.PasswordHash == "" {
		return core.User{}, ErrBadLogin
	}
	return user, nil
}

// ApplyEnvCredentials gives the installation's user the username and password
// from the environment, as SignUp with claim does. If the user already has a
// password, it changes nothing and returns ErrHasPassword, so that the caller
// can warn that the variables are not read.
func (a *App) ApplyEnvCredentials(ctx context.Context, username, password string) error {
	user, err := a.store.Installation(ctx)
	if err != nil {
		return err
	}
	if user.PasswordHash != "" {
		return ErrHasPassword
	}
	name, hash, err := checkCredentials(ctx, username, password)
	if err != nil {
		return err
	}
	return a.store.InTx(ctx, func(s core.Store) error {
		_, err := setCredentials(ctx, s, name, hash)
		return err
	})
}
