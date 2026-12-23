package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/yuin/goldmark"

	"blog/internal/api"
	"blog/internal/auth"
	"blog/internal/config"
	"blog/internal/storage"
	"blog/internal/web"
)

func main() {
	cfg := config.Load()
	if cfg.AdminToken == "" || len(cfg.SessionSecret) < 16 {
		log.Fatal("BLOG_ADMIN_TOKEN 和 BLOG_SESSION_SECRET (至少 16 字符) 为必填")
	}

	st, err := storage.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	renderer, err := web.NewRenderer()
	if err != nil {
		log.Fatalf("templates: %v", err)
	}

	authMgr := auth.NewManager(cfg.SessionSecret, cfg.CookieSecure)
	webHandler := &web.Handler{
		Store: st,
		Auth:  authMgr,
		MD:    goldmark.New(),
	}

	webEcho := echo.New()

	staticFS, err := web.StaticFS()
	if err != nil {
		log.Fatalf("static: %v", err)
	}
	webEcho.StaticFS("/static", staticFS)
	webEcho.HideBanner = true
	webEcho.Renderer = renderer
	webEcho.Use(middleware.Logger(), middleware.Recover())
	webEcho.GET("/", webHandler.Index)
	webEcho.GET("/p/:slug", webHandler.Post)
	webEcho.GET("/login", webHandler.LoginPage)
	webEcho.POST("/login", webHandler.Login)
	webEcho.POST("/logout", webHandler.Logout)
	webEcho.GET("/healthz", webHandler.Health)
	webEcho.GET("/readyz", webHandler.Ready)
	webEcho.HTTPErrorHandler = func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}
		code := http.StatusInternalServerError
		var he *echo.HTTPError
		if errors.As(err, &he) {
			code = he.Code
		}
		if code == http.StatusNotFound {
			if renderErr := c.Render(http.StatusNotFound, "notfound", web.PageData{Title: "404"}); renderErr != nil {
				c.Logger().Error(renderErr)
			}
			return
		}
		c.String(code, http.StatusText(code))
	}

	apiHandler := &api.Handler{Store: st}
	adminEcho := echo.New()
	adminEcho.HideBanner = true
	adminEcho.Use(middleware.Logger(), middleware.Recover(), api.RequireBearer(cfg.AdminToken))
	adminEcho.GET("/api/users", apiHandler.ListUsers)
	adminEcho.POST("/api/users", apiHandler.CreateUser)
	adminEcho.DELETE("/api/users/:name", apiHandler.DeleteUser)
	adminEcho.PUT("/api/users/:name/trust", apiHandler.SetTrusted)
	adminEcho.GET("/api/posts", apiHandler.ListPosts)
	adminEcho.GET("/api/posts/:slug", apiHandler.GetPost)
	adminEcho.PUT("/api/posts/:slug", apiHandler.PutPost)
	adminEcho.DELETE("/api/posts/:slug", apiHandler.DeletePost)

	go func() {
		log.Printf("web 监听 %s", cfg.WebAddr)
		if err := webEcho.Start(cfg.WebAddr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("web: %v", err)
		}
	}()

	go func() {
		log.Printf("admin 监听 %s", cfg.AdminAddr)
		if err := adminEcho.Start(cfg.AdminAddr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("admin: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()
	_ = webEcho.Shutdown(ctx)
	_ = adminEcho.Shutdown(ctx)
}
