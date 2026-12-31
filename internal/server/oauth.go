package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

const (
	mcpPath              = "/mcp"
	authorizePath        = "/oauth/authorize"
	tokenPath            = "/oauth/token"
	resourceMetadataPath = "/.well-known/oauth-protected-resource" + mcpPath
	serverMetadataPath   = "/.well-known/oauth-authorization-server"

	// codeAge is how long the app has to exchange a code for a token.
	codeAge = time.Minute
)

// The one app that can ask for access. The id is the address of a document where
// ChatGPT describes itself, which has this redirect address. It is not fetched:
// the two are the same for every ChatGPT.
const (
	appTitle    = "ChatGPT"
	appName     = "chatgpt" // the author of what it does
	appID       = "https://chatgpt.com/oauth/client.json"
	appRedirect = "https://chatgpt.com/connector_platform_oauth_redirect"
	appSite     = "https://chatgpt.com"
)

// oauth lets a person give an app a token for the MCP server without copying
// one: OAuth 2.1 with a code and PKCE, as the authorization of MCP has it. The
// app sends the person to a page of witt that asks them, and gets a code, which
// it exchanges for the token.
type oauth struct {
	acc    *accounts
	issuer string // the address of the server, which is who gives the tokens

	mu sync.Mutex
	// codes has the last code of each user, so that only people with an account
	// take up memory. They are lost when the server restarts.
	codes map[uuid.UUID]grant
}

// grant is what a code can be exchanged for: a token of a user, by the app that
// knows the text with the hash challenge.
type grant struct {
	codeHash  []byte
	challenge string
	till      time.Time
}

func newOAuth(acc *accounts, host string) *oauth {
	return &oauth{acc: acc, issuer: "https://" + strings.ToLower(host), codes: map[uuid.UUID]grant{}}
}

func (o *oauth) routes(r chi.Router) {
	r.Get(resourceMetadataPath, handle(o.resourceMetadata))
	r.Get(serverMetadataPath, handle(o.serverMetadata))
	r.Get(authorizePath, o.authorize)
	r.Post(authorizePath, o.answer)
	r.Post(tokenPath, o.token)
}

// resource is the address of the MCP server, the only thing that the tokens open.
func (o *oauth) resource() string { return o.issuer + mcpPath }

// challenge tells a client of the MCP server where to learn how to get a token.
func (o *oauth) challenge() string {
	return bearerChallenge + `, resource_metadata="` + o.issuer + resourceMetadataPath + `", scope="` + db.ScopeMCP + `"`
}

type resourceMetadataJSON struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	Scopes               []string `json:"scopes_supported"`
}

func (o *oauth) resourceMetadata(*http.Request) (int, any, error) {
	return http.StatusOK, resourceMetadataJSON{o.resource(), []string{o.issuer}, []string{db.ScopeMCP}}, nil
}

type serverMetadataJSON struct {
	Issuer           string   `json:"issuer"`
	Authorize        string   `json:"authorization_endpoint"`
	Token            string   `json:"token_endpoint"`
	Scopes           []string `json:"scopes_supported"`
	ResponseTypes    []string `json:"response_types_supported"`
	GrantTypes       []string `json:"grant_types_supported"`
	TokenAuth        []string `json:"token_endpoint_auth_methods_supported"`
	ChallengeMethods []string `json:"code_challenge_methods_supported"`
	ClientDocuments  bool     `json:"client_id_metadata_document_supported"`
	IssuerInAnswer   bool     `json:"authorization_response_iss_parameter_supported"`
}

func (o *oauth) serverMetadata(*http.Request) (int, any, error) {
	return http.StatusOK, serverMetadataJSON{
		Issuer:           o.issuer,
		Authorize:        o.issuer + authorizePath,
		Token:            o.issuer + tokenPath,
		Scopes:           []string{db.ScopeMCP},
		ResponseTypes:    []string{"code"},
		GrantTypes:       []string{"authorization_code"},
		TokenAuth:        []string{"none"},
		ChallengeMethods: []string{"S256"},
		ClientDocuments:  true,
		IssuerInAnswer:   true,
	}, nil
}

// person returns the signed-in person whom the app sent with a valid request.
// Otherwise it answers: a request that is not of the app is refused here, never
// sent anywhere, and a wrong one of the app goes back to it.
func (o *oauth) person(w http.ResponseWriter, r *http.Request) (user core.User, ok bool) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || q.Get("client_id") != appID || q.Get("redirect_uri") != appRedirect {
		renderRefused(w, http.StatusBadRequest, "Cannot connect this app",
			"Only "+appTitle+" can ask for access to witt here. Give another app a token, which you make in Settings.")
		return core.User{}, false
	}
	challenge, err := base64.RawURLEncoding.DecodeString(q.Get("code_challenge"))
	wrong := ""
	switch {
	case q.Get("response_type") != "code":
		wrong = "unsupported_response_type"
	case q.Get("code_challenge_method") != "S256", err != nil, len(challenge) != sha256.Size:
		wrong = "invalid_request"
	case q.Get("resource") != o.resource():
		wrong = "invalid_target"
	}
	if wrong != "" {
		o.back(w, r, "error", wrong)
		return core.User{}, false
	}
	user, found, err := o.acc.sessionUser(r)
	if err != nil {
		log.Printf("check session: %v", err)
		renderRefused(w, http.StatusServiceUnavailable, "Cannot connect", sessionUnavailable)
		return core.User{}, false
	}
	if !found {
		http.Redirect(w, r, "/login?"+r.URL.RawQuery, http.StatusSeeOther)
		return core.User{}, false
	}
	return user, true
}

func renderRefused(w http.ResponseWriter, status int, title, message string) {
	renderPage(w, status, "refused.html", struct{ Title, Message string }{title, message}, "'none'")
}

// back sends the person back to the app with an answer. The app checks the state,
// which is its own, and that the answer is from this issuer.
func (o *oauth) back(w http.ResponseWriter, r *http.Request, name, value string) {
	answer := url.Values{name: {value}, "iss": {o.issuer}}
	if q := r.URL.Query(); q.Has("state") {
		answer.Set("state", q.Get("state"))
	}
	http.Redirect(w, r, appRedirect+"?"+answer.Encode(), http.StatusSeeOther)
}

// authorize asks the person whether the app can have access.
func (o *oauth) authorize(w http.ResponseWriter, r *http.Request) {
	if user, ok := o.person(w, r); ok {
		o.ask(w, r, http.StatusOK, user, "")
	}
}

func (o *oauth) ask(w http.ResponseWriter, r *http.Request, status int, user core.User, message string) {
	renderPage(w, status, "consent.html", struct {
		Title, Message, Action, App, Site string
		User                              core.User
		Days                              int
	}{
		"Connect " + appTitle + " to witt", message, authorizePath + "?" + r.URL.RawQuery, appTitle, strings.TrimPrefix(appSite, "https://"),
		user, int(db.ConnectionAge.Hours() / 24),
	}, "'self' "+appSite)
}

// answer takes what the person has pressed.
func (o *oauth) answer(w http.ResponseWriter, r *http.Request) {
	user, ok := o.person(w, r)
	if !ok {
		return
	}
	if err := parseForm(w, r); err != nil {
		o.ask(w, r, http.StatusBadRequest, user, "Could not read the form. Try again.")
		return
	}
	if r.PostForm.Get("answer") != "allow" {
		o.back(w, r, "error", "access_denied")
		return
	}
	// The page may be from before a sign-in to another account in another tab.
	if r.PostForm.Get("user") != user.ID.String() {
		o.ask(w, r, http.StatusConflict, user, "You are signed in to another account now. Check whose notes these are.")
		return
	}
	o.back(w, r, "code", o.newCode(user.ID, r.URL.Query().Get("code_challenge"), time.Now()))
}

// newCode returns a code for a token of the user, in the place of their last one.
func (o *oauth) newCode(userID uuid.UUID, challenge string, now time.Time) string {
	code := rand.Text()
	o.mu.Lock()
	defer o.mu.Unlock()
	// The challenge is a part of the address of the request, which is not kept with it.
	o.codes[userID] = grant{db.HashToken(code), strings.Clone(challenge), now.Add(codeAge)}
	return code
}

// useCode returns the user of a code, which then no longer works. The verifier
// shows that it is the app that asked for the code; PKCE sets its length.
func (o *oauth) useCode(code, verifier string, now time.Time) (userID uuid.UUID, ok bool) {
	if len(verifier) < 43 || len(verifier) > 128 {
		return uuid.Nil, false
	}
	hash := db.HashToken(code)
	verifierHash := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(verifierHash[:])
	o.mu.Lock()
	defer o.mu.Unlock()
	for userID, g := range o.codes {
		if !now.Before(g.till) {
			delete(o.codes, userID)
			continue
		}
		if subtle.ConstantTimeCompare(hash, g.codeHash) == 1 && subtle.ConstantTimeCompare([]byte(challenge), []byte(g.challenge)) == 1 {
			delete(o.codes, userID)
			return userID, true
		}
	}
	return uuid.Nil, false
}

type grantedJSON struct {
	Token     string `json:"access_token"`
	Type      string `json:"token_type"`
	ExpiresIn int    `json:"expires_in"` // in seconds
	Scope     string `json:"scope"`
}

// token exchanges a code for a token. It is the app that asks, not the person.
func (o *oauth) token(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, code string) { write(w, status, errorJSON{code}) }
	if err := parseForm(w, r); err != nil {
		refuse(http.StatusBadRequest, "invalid_request")
		return
	}
	// What the code is bound to anyway can be left out, but not be another.
	other := func(name, want string) bool { return r.PostForm.Has(name) && r.PostForm.Get(name) != want }
	switch {
	case r.PostForm.Get("client_id") != appID:
		refuse(http.StatusUnauthorized, "invalid_client")
		return
	case r.PostForm.Get("grant_type") != "authorization_code":
		refuse(http.StatusBadRequest, "unsupported_grant_type")
		return
	case other("resource", o.resource()):
		refuse(http.StatusBadRequest, "invalid_target")
		return
	case other("redirect_uri", appRedirect):
		refuse(http.StatusBadRequest, "invalid_grant")
		return
	}
	userID, ok := o.useCode(r.PostForm.Get("code"), r.PostForm.Get("code_verifier"), time.Now())
	if !ok {
		refuse(http.StatusBadRequest, "invalid_grant")
		return
	}
	_, secret, err := o.acc.newToken(r.Context(), userID, db.ScopeMCP, appName)
	if err != nil {
		log.Printf("connect an app: %v", err)
		refuse(http.StatusInternalServerError, "server_error")
		return
	}
	write(w, http.StatusOK, grantedJSON{secret, "Bearer", int(db.ConnectionAge.Seconds()), db.ScopeMCP})
}
