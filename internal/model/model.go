package model

import (
	"time"
)

const (
	VisibilityPublic  = 0
	VisibilityLogin   = 1
	VisibilityTrusted = 2
)

var beiJing = time.FixedZone("CST", 8*3600)

type User struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	Trusted      bool      `json:"trusted"`
	CreatedAt    time.Time `json:"created_at"`
}

type Post struct {
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Visibility int       `json:"visibility"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (p *Post) Canview(u *User) bool {
	switch p.Visibility {
	case VisibilityPublic:
		return true
	case VisibilityLogin:
		return u != nil
	case VisibilityTrusted:
		return u != nil && u.Trusted
	default:
		return false
	}
}

func (p Post) UpdatedAtCST() string {
	return p.UpdatedAt.In(beiJing).Format("2006-01-02 15:04")
}

func (p Post) UpdatedDateCST() string {
	return p.UpdatedAt.In(beiJing).Format("2006-01-02")
}
