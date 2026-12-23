package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"blog/internal/model"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
	ErrConflict = errors.New("already exists")
	SlugRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	UsernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)
)

type Store struct {
	mu    sync.RWMutex
	dir   string
	users map[string]model.User
	posts map[string]model.Post
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "posts"), 0o755); err != nil {
		return nil, err
	}

	s := &Store{
		dir:   dir,
		users: map[string]model.User{},
		posts:  map[string]model.Post{},
	}

	b, err := os.ReadFile(filepath.Join(dir, "users.json"))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &s.users); err != nil {
			return nil, fmt.Errorf("parse users.json: %w", err)
		}
	case os.IsNotExist(err):
	default:
		return nil, err
	}

	entries, err := os.ReadDir(filepath.Join(dir, "posts"))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		
		data, err := os.ReadFile(filepath.Join(dir, "posts", e.Name()))
		if err != nil {
			return nil, err
		}

		var p model.Post
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}

		if p.Slug == "" {
			p.Slug = strings.TrimSuffix(e.Name(), ".json")
		}
		s.posts[p.Slug] = p
	}
	return s, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func WriteJsonAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (s *Store) saveUsersLocked() error {
	return WriteJsonAtomic(filepath.Join(s.dir, "users.json"), s.users)
}

func (s *Store) User(name string) (model.User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[name]
	return u, ok
}

func (s *Store) ListUsers() []model.User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Username < out[j].Username
	})
	return out
}

func (s *Store) CreateUser(name, password string, trusted bool) (model.User, error) {
	if !UsernameRe.MatchString(name) {
		return model.User{}, fmt.Errorf("%w: username 需为 3-32 位 [a-zA-Z0-9_.-]", ErrInvalid)
	}

	if len(password) < 8 {
		return model.User{}, fmt.Errorf("%w: password 至少 8 位", ErrInvalid)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return model.User{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[name]; ok {
		return model.User{}, ErrConflict
	}

	u := model.User{
		Username:     name,
		PasswordHash: string(hash),
		Trusted:      trusted,
		CreatedAt:    time.Now().UTC(),
	}
	s.users[name] = u
	if err := s.saveUsersLocked(); err != nil {
		delete(s.users, name)
		return model.User{}, err
	}
	return u, nil
}

func (s *Store) SetTrusted(name string, trusted bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[name]
	if !ok {
		return ErrNotFound
	}

	u.Trusted = trusted
	s.users[name] = u
	return s.saveUsersLocked()
}

func (s *Store) DeleteUser(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[name]; !ok {
		return ErrNotFound
	}

	delete(s.users, name)
	return s.saveUsersLocked()
}

func (s *Store) Authenticate(name, password string) (model.User, bool) {
	u, ok := s.User(name)
	if !ok {
		return model.User{}, false
	}

	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return model.User{}, false
	}
	return u, true
}

func (s *Store) UpsertPost(p model.Post) (model.Post, error) {
	if !SlugRe.MatchString(p.Slug) {
		return model.Post{}, fmt.Errorf("%w: slug 需匹配 [a-z0-9][a-z0-9-]{0,63}", ErrInvalid)
	}

	if strings.TrimSpace(p.Title) == "" {
		return model.Post{}, fmt.Errorf("%w: title 必填", ErrInvalid)
	}

	if p.Visibility < 0 || p.Visibility > 2 {
		return model.Post{}, fmt.Errorf("%w: visibility 只能是 0, 1, 2", ErrInvalid)
	}

	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	old, exists := s.posts[p.Slug]
	if exists {
		p.CreatedAt = old.CreatedAt
	} else {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	s.posts[p.Slug] = p

	if err := WriteJsonAtomic(filepath.Join(s.dir, "posts", p.Slug+".json"), p); err != nil {
		if exists {
			s.posts[p.Slug] = old
		} else {
			delete(s.posts, p.Slug)
		}
		return model.Post{}, err
	}
	return p, nil
}

func (s *Store) Post(slug string) (model.Post, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.posts[slug]
	return p, ok
}

func (s *Store) ListPosts() []model.Post {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Post, 0, len(s.posts))
	for _, p := range s.posts {
		out = append(out, p)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})

	return out
}

func (s *Store) DeletePost(slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.posts[slug]; !ok {
		return ErrNotFound
	}
	delete(s.posts, slug)
	
	if err := os.Remove(filepath.Join(s.dir, "posts", slug+".json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}