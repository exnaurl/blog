package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"blog/internal/model"
	"blog/internal/storage"
)

type Handler struct {
	Store *storage.Store
}

func RequireBearer(token string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			got := strings.TrimPrefix(c.Request().Header.Get("Authorization"), "Bearer")
			if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				c.Response().Header().Set("WWW-Authenticate", `Bearer realm="blog"`)
				return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
			}
			return next(c)
		}
	}
}

func storeError(err error) error {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	case errors.Is(err, storage.ErrInvalid):
		return echo.NewHTTPError(http.StatusConflict, err.Error())
	case errors.Is(err, storage.ErrConflict):
		return echo.NewHTTPError(http.StatusConflict, err.Error())
	default:
		return err
	}
}

func (h *Handler) ListUsers(c echo.Context) error {
	users := h.Store.ListUsers()
	out := make([]map[string]any, 0, len(users))
	for _, u := range users {
		out = append(out, map[string]any{
			"username": u.Username,
			"trusted": u.Trusted,
			"created_at": u.CreatedAt,
		})
	}
	return c.JSON(http.StatusOK, out)
}

func (h *Handler) CreateUser(c echo.Context) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Trusted  bool   `json:"trusted"`
	}
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	u, err := h.Store.CreateUser(req.Username, req.Password, req.Trusted)
	if err != nil {
		return storeError(err)
	}
	return c.JSON(http.StatusCreated, map[string]any{
		"username": u.Username,
		"trusted":  u.Trusted,
	})
}

func (h *Handler) DeleteUser(c echo.Context) error {
	if err := h.Store.DeleteUser(c.Param("name")); err != nil {
		return storeError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) SetTrusted(c echo.Context) error {
	var req struct {
		Trusted bool `json:"trusted"`
	}
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	name := c.Param("name")
	if err := h.Store.SetTrusted(name, req.Trusted); err != nil {
		return storeError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"username": name,
		"trusted":  req.Trusted,
	})
}

func (h *Handler) ListPosts(c echo.Context) error {
	return c.JSON(http.StatusOK, h.Store.ListPosts())
}

func (h *Handler) GetPost(c echo.Context) error {
	p, ok := h.Store.Post(c.Param("slug"))
	if !ok {
		return storeError(storage.ErrNotFound)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) PutPost(c echo.Context) error {
	var req struct {
		Title 	   string `json:"title"`
		Body 	   string `json:"body"`
		Visibility int 	  `json:"visibility"`
	}
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	p, err := h.Store.UpsertPost(model.Post{
		Slug: 		c.Param("slug"),
		Title: 	    req.Title,
		Body:       req.Body,
		Visibility: req.Visibility,
	})
	if err != nil {
		return storeError(err)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) DeletePost(c echo.Context) error {
	if err := h.Store.DeletePost(c.Param("slug")); err != nil {
		return storeError(err)
	}
	return c.NoContent(http.StatusNoContent)
}