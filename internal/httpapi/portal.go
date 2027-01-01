package httpapi

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/clean"
	"goldenhour/internal/library"
)

const (
	sessionCookie = "golden_session"
	sessionLength = 12 * time.Hour
	hashRounds    = 600_000
	maxBodyBytes  = 64 << 10
	maxFileBytes  = 4 << 20 // a base64 picture of 5 MB is the most that the models take
)

// NoticeReader turns a file into the draft of a notice.
type NoticeReader interface {
	DraftNotice(ctx context.Context, file []byte) (llm.NoticeDraft, []llm.Call, error)
}

// Portal serves the admin panel and the bank portal.
type Portal struct {
	Store  *postgres.Store
	Log    *slog.Logger
	Reader NoticeReader // may be nil: then officers type their notices

	mu    sync.Mutex
	tries map[string]*rate.Limiter // sign-in attempts per email
}

// Routes adds the portal's routes. Changes are accepted from our own pages only.
func (p *Portal) Routes(mux *http.ServeMux, webDir string) {
	p.tries = map[string]*rate.Limiter{}
	guard := http.NewCrossOriginProtection()
	handle := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, guard.Handler(h)) }

	handle("POST /api/signup", p.signUp)
	handle("POST /api/signin", p.signIn)
	handle("POST /api/signout", p.signOut)
	handle("GET /api/me", p.me)

	handle("GET /api/cases", p.user(p.cases))
	handle("GET /api/cases/{id}", p.user(p.caseDetail))
	handle("GET /api/replies", p.user(p.replies))
	handle("GET /api/documents", p.user(p.documents))
	handle("GET /api/notices", p.officer(p.notices))
	handle("POST /api/notices", p.officer(p.saveNotice))
	handle("POST /api/notices/draft", p.officer(p.draftNotice))
	handle("PUT /api/notices/{id}", p.officer(p.saveNotice))
	handle("DELETE /api/notices/{id}", p.officer(p.removeNotice))
	handle("POST /api/decisions/{id}/correction", p.officer(p.correct))

	handle("GET /api/admin/overview", p.admin(p.overview))
	handle("POST /api/admin/banks/{bank}", p.admin(p.setBank))
	handle("POST /api/admin/users/{id}", p.admin(p.setUser))

	if info, err := os.Stat(webDir); err == nil && info.IsDir() {
		mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	} else {
		p.Log.Warn("the web pages are not built", "dir", webDir)
	}
}

// HashPassword returns a salted hash of a password.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails, see crypto/rand
	key, err := pbkdf2.Key(sha256.New, password, salt, hashRounds, 32)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(key), nil
}

func passwordFits(password, stored string) bool {
	saltHex, keyHex, _ := strings.Cut(stored, ":")
	salt, err1 := hex.DecodeString(saltHex)
	want, err2 := hex.DecodeString(keyHex)
	got, err3 := pbkdf2.Key(sha256.New, password, salt, hashRounds, 32)
	return errors.Join(err1, err2, err3) == nil && subtle.ConstantTimeCompare(got, want) == 1
}

type userKey struct{}

func userOf(ctx context.Context) postgres.User { return *ctx.Value(userKey{}).(*postgres.User) }

// signedIn finds the user behind a request, or returns nil.
func (p *Portal) signedIn(r *http.Request) (*postgres.User, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil, nil
	}
	return p.Store.UserBySession(r.Context(), hashToken(cookie.Value))
}

// user lets in our admin, and approved officers of approved banks. The status is
// read for every request, so a suspension works at once.
func (p *Portal) user(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := p.signedIn(r)
		switch {
		case err != nil:
			p.fail(w, err)
		case u == nil:
			answer(w, http.StatusUnauthorized, "Please sign in.")
		case u.Role != "ADMIN" && (u.Status != "APPROVED" || u.BankStatus != "APPROVED"):
			answer(w, http.StatusForbidden, "Your bank's access is not active.")
		default:
			next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
		}
	}
}

func (p *Portal) only(role string, next http.HandlerFunc) http.HandlerFunc {
	return p.user(func(w http.ResponseWriter, r *http.Request) {
		if userOf(r.Context()).Role != role {
			answer(w, http.StatusForbidden, "This page is not for your role.")
			return
		}
		next(w, r)
	})
}

func (p *Portal) admin(next http.HandlerFunc) http.HandlerFunc   { return p.only("ADMIN", next) }
func (p *Portal) officer(next http.HandlerFunc) http.HandlerFunc { return p.only("OFFICER", next) }

func (p *Portal) signUp(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password, Bank string }
	if !read(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	switch {
	case !strings.Contains(in.Email, "@") || len(in.Email) > 200:
		answer(w, http.StatusBadRequest, "Please enter a valid email address.")
		return
	case len(in.Password) < 10 || len(in.Password) > 200:
		answer(w, http.StatusBadRequest, "Please choose a password of at least 10 characters.")
		return
	case !slices.Contains(library.Banks, in.Bank):
		answer(w, http.StatusBadRequest, "Please choose your bank.")
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		p.fail(w, err)
		return
	}
	err = p.Store.SignUp(r.Context(), in.Email, hash, in.Bank)
	if errors.Is(err, postgres.ErrEmailTaken) {
		answer(w, http.StatusConflict, "This email already has an account.")
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	p.startSession(w, r, in.Email)
}

func (p *Portal) signIn(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !read(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !p.mayTry(in.Email) {
		answer(w, http.StatusTooManyRequests, "Too many attempts. Please wait a minute.")
		return
	}
	u, err := p.Store.UserByEmail(r.Context(), in.Email)
	if err != nil {
		p.fail(w, err)
		return
	}
	if u == nil || !passwordFits(in.Password, u.PasswordHash) {
		answer(w, http.StatusUnauthorized, "The email or the password is wrong.")
		return
	}
	p.startSession(w, r, in.Email)
}

func (p *Portal) mayTry(email string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.tries) > 10_000 {
		clear(p.tries)
	}
	if p.tries[email] == nil {
		p.tries[email] = rate.NewLimiter(rate.Every(10*time.Second), 6)
	}
	return p.tries[email].Allow()
}

func (p *Portal) startSession(w http.ResponseWriter, r *http.Request, email string) {
	u, err := p.Store.UserByEmail(r.Context(), email)
	if err != nil || u == nil {
		p.fail(w, err)
		return
	}
	token := rand.Text()
	expires := time.Now().Add(sessionLength)
	if err := p.Store.StartSession(r.Context(), hashToken(token), u.ID, expires); err != nil {
		p.fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Expires: expires, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	write(w, u)
}

func (p *Portal) signOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := p.Store.EndSession(r.Context(), hashToken(cookie.Value)); err != nil {
			p.fail(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1})
	write(w, struct{}{})
}

// me also answers people who still wait for approval, so that the page can say so.
func (p *Portal) me(w http.ResponseWriter, r *http.Request) {
	u, err := p.signedIn(r)
	if err != nil {
		p.fail(w, err)
		return
	}
	write(w, u)
}

func (p *Portal) cases(w http.ResponseWriter, r *http.Request) {
	u := userOf(r.Context())
	list, err := p.Store.Cases(r.Context(), u.Bank)
	if err != nil {
		p.fail(w, err)
		return
	}
	if u.Role != "ADMIN" {
		for i := range list {
			list[i].CostUSD = 0
		}
	}
	write(w, orEmpty(list))
}

func (p *Portal) caseDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		answer(w, http.StatusNotFound, "There is no such case.")
		return
	}
	u := userOf(r.Context())
	d, err := p.Store.CaseDetail(r.Context(), id, u.Bank)
	if err != nil {
		p.fail(w, err)
		return
	}
	if d == nil { // the same answer whether it does not exist or belongs to others
		answer(w, http.StatusNotFound, "There is no such case.")
		return
	}
	if u.Role != "ADMIN" {
		forBank(d, u.Bank)
	}
	write(w, d)
}

func (p *Portal) replies(w http.ResponseWriter, r *http.Request) {
	list, err := p.Store.Replies(r.Context(), userOf(r.Context()).Bank)
	if err != nil {
		p.fail(w, err)
		return
	}
	write(w, orEmpty(list))
}

func (p *Portal) documents(w http.ResponseWriter, r *http.Request) {
	bank := userOf(r.Context()).Bank
	docs := []library.Document{}
	for _, d := range library.All() {
		if bank == "" || d.Issuer == bank || d.Issuer == library.City {
			docs = append(docs, d)
		}
	}
	changed, err := p.Store.DocumentsOfRuns(r.Context(), bank)
	if err != nil {
		p.fail(w, err)
		return
	}
	for _, raw := range changed {
		var d library.Document
		if json.Unmarshal(raw, &d) == nil {
			docs = append(docs, d)
		}
	}
	write(w, docs)
}

func (p *Portal) notices(w http.ResponseWriter, r *http.Request) {
	list, err := p.Store.Notices(r.Context(), userOf(r.Context()).Bank)
	if err != nil {
		p.fail(w, err)
		return
	}
	write(w, orEmpty(list))
}

func (p *Portal) saveNotice(w http.ResponseWriter, r *http.Request) {
	var in struct{ Title, Body string }
	if !read(w, r, &in) {
		return
	}
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if in.Title == "" || in.Body == "" || len(in.Title) > 300 || len(in.Body) > 10_000 {
		answer(w, http.StatusBadRequest, "A notice needs a title and a text.")
		return
	}
	var id int64
	if raw := r.PathValue("id"); raw != "" {
		id, _ = strconv.ParseInt(raw, 10, 64)
		if id <= 0 {
			answer(w, http.StatusNotFound, "There is no such notice.")
			return
		}
	}
	found, err := p.Store.SaveNotice(r.Context(), userOf(r.Context()), id, in.Title, in.Body)
	p.done(w, found, err, "There is no such notice.")
}

// draftNotice reads a file and returns a draft. Nothing is published: the officer
// checks the text first, because a model can misread a date.
func (p *Portal) draftNotice(w http.ResponseWriter, r *http.Request) {
	if p.Reader == nil {
		answer(w, http.StatusServiceUnavailable, "Files cannot be read now. Please type the notice.")
		return
	}
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFileBytes))
	if err != nil {
		answer(w, http.StatusRequestEntityTooLarge, "The file is too large. The most is 4 MB.")
		return
	}
	draft, calls, err := p.Reader.DraftNotice(r.Context(), file)
	for _, c := range calls {
		saveErr := p.Store.AddModelCall(context.WithoutCancel(r.Context()), "", postgres.ModelCall{Purpose: c.Purpose, Model: c.Model, Status: c.Status,
			InputTokens: c.InputTokens, CachedTokens: c.CacheReadTokens, OutputTokens: c.OutputTokens, CostUSD: c.CostUSD, Duration: c.Duration})
		if saveErr != nil {
			p.Log.Error("could not store a model request", "err", saveErr)
		}
	}
	switch {
	case errors.Is(err, llm.ErrFileType):
		answer(w, http.StatusUnsupportedMediaType, "Please use a PDF, a picture (JPEG, PNG, WebP or GIF) or a text file. Sound and video cannot be read.")
	case err != nil:
		p.Log.Error("no model could read a notice file", "err", err)
		answer(w, http.StatusBadGateway, "The file could not be read now. Please try again, or type the notice.")
	case !draft.Readable:
		answer(w, http.StatusUnprocessableEntity, "We cannot read a notice in this file. Please use a clearer picture, or type the notice.")
	default:
		write(w, map[string]string{"title": draft.Title, "body": draft.Body})
	}
}

func (p *Portal) removeNotice(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	found, err := p.Store.RemoveNotice(r.Context(), userOf(r.Context()), id)
	p.done(w, found, err, "There is no such notice.")
}

func (p *Portal) correct(w http.ResponseWriter, r *http.Request) {
	var in struct{ Reason string }
	if !read(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if len(in.Reason) < 5 || len(in.Reason) > 2000 {
		answer(w, http.StatusBadRequest, "Please say in a few words why the decision is wrong.")
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	found, err := p.Store.Correct(r.Context(), userOf(r.Context()), id, in.Reason)
	p.done(w, found, err, "There is no such decision.")
}

func (p *Portal) overview(w http.ResponseWriter, r *http.Request) {
	o, err := p.Store.Overview(r.Context())
	if err != nil {
		p.fail(w, err)
		return
	}
	o.Banks, o.Users, o.Runs, o.Models, o.Failures = orEmpty(o.Banks), orEmpty(o.Users), orEmpty(o.Runs), orEmpty(o.Models), orEmpty(o.Failures)
	write(w, o)
}

func (p *Portal) setBank(w http.ResponseWriter, r *http.Request) {
	if status, ok := newStatus(w, r); ok {
		p.done(w, true, p.Store.SetBankStatus(r.Context(), r.PathValue("bank"), status), "")
	}
}

func (p *Portal) setUser(w http.ResponseWriter, r *http.Request) {
	if status, ok := newStatus(w, r); ok {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		p.done(w, true, p.Store.SetUserStatus(r.Context(), id, status), "")
	}
}

func newStatus(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct{ Status string }
	if !read(w, r, &in) {
		return "", false
	}
	if in.Status != "APPROVED" && in.Status != "SUSPENDED" {
		answer(w, http.StatusBadRequest, "The status must be APPROVED or SUSPENDED.")
		return "", false
	}
	return in.Status, true
}

func (p *Portal) done(w http.ResponseWriter, found bool, err error, missing string) {
	switch {
	case err != nil:
		p.fail(w, err)
	case !found:
		answer(w, http.StatusNotFound, missing)
	default:
		write(w, struct{}{})
	}
}

func (p *Portal) fail(w http.ResponseWriter, err error) {
	p.Log.Error("a portal request failed", "err", err)
	answer(w, http.StatusInternalServerError, "Something went wrong on our side. Please try again.")
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err == nil {
		err = json.Unmarshal(clean.JSON(raw), into)
	}
	if err != nil {
		answer(w, http.StatusBadRequest, "The request could not be read.")
		return false
	}
	return true
}

func answer(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func write(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(body)
}

func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
