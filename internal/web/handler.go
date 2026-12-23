package web

import (
	"bytes"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/yuin/goldmark"

	"blog/internal/auth"
	"blog/internal/model"
	"blog/internal/storage"
)

type PageData struct {
	Title string
	User  *model.User
	Posts []model.Post
	Post  model.Post
	Body  template.HTML
	Error string
	Next  string
}

type Handler struct {
	Store *storage.Store
	Auth  *auth.Manager
	MD    goldmark.Markdown
}

func (h *Handler) CurrentUser(c echo.Context) *model.User {
	ck, err := c.Cookie(auth.CookieName)
	if err != nil {
		return nil
	}

	name, ok := h.Auth.Parse(ck.Value)
	if !ok {
		return nil
	}

	u, ok := h.Store.User(name)
	if !ok {
		return nil
	}
	return &u
}

func (h *Handler) Index(c echo.Context) error {
	u := h.CurrentUser(c)

	all := h.Store.ListPosts()
	out := make([]model.Post, 0, len(all))
	for _, p := range all {
		if p.Canview(u) {
			out = append(out, p)
		}
	}
	return c.Render(http.StatusOK, "index", PageData{
		User:  u,
		Posts: out,
	})
}

func (h *Handler) Post(c echo.Context) error {
	u := h.CurrentUser(c)
	p, ok := h.Store.Post(c.Param("slug"))
	if !ok || !p.Canview(u) {
		return c.Render(http.StatusNotFound, "notfound", PageData{
			User:  u,
			Title: "404",
		})
	}

	var buf bytes.Buffer
	if err := h.MD.Convert([]byte(p.Body), &buf); err != nil {
		return err
	}
	return c.Render(http.StatusOK, "post", PageData{
		User:  u,
		Post:  p,
		Body:  template.HTML(buf.String()),
		Title: p.Title,
	})
}

func (h *Handler) LoginPage(c echo.Context) error {
	if h.CurrentUser(c) != nil {
		return c.Redirect(http.StatusFound, "/")
	}
	return c.Render(http.StatusOK, "login", PageData{Next: c.QueryParam("next"), Title: "登录"})
}

func (h *Handler) Login(c echo.Context) error {
	name := strings.TrimSpace(c.FormValue("username"))
	password := c.FormValue("password")
	next := c.FormValue("next")
	u, ok := h.Store.Authenticate(name, password)
	if !ok {
		return c.Render(http.StatusUnauthorized, "login", PageData{
			Error: "用户名或密码错误", Next: next, Title: "登录",
		})
	}
	c.SetCookie(h.Auth.Cookie(u.Username))

	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		next = "/"
	}
	return c.Redirect(http.StatusSeeOther, next)
}

func (h *Handler) Logout(c echo.Context) error {
	c.SetCookie(h.Auth.ClearCookie())
	return c.Redirect(http.StatusOK, "/")
}

func (h *Handler) Health(c echo.Context) error {
	return c.String(http.StatusOK, "ok")
}

func (h *Handler) Ready(c echo.Context) error {
	f, err := os.CreateTemp(filepath.Join(h.Store.Dir(), "posts"), ".ready-*")
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "data dir not writable")
	}

	name := f.Name()
	f.Close()
	os.Remove(name)
	return c.String(http.StatusOK, "ok")
}
