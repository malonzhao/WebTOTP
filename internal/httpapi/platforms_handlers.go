package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/malonzhao/WebTOTP/internal/store"
)

// defaultPlatformLimit 是平台列表默认的每页条数。
const defaultPlatformLimit = 10

// platformNameMessage 是平台名称缺失或类型不对时的消息。
const platformNameMessage = "Platform name must be a string"

// errPlatformNotFound 是平台不存在时的 404。
var errPlatformNotFound = notFound("Platform not found")

// errPlatformExists 是平台重名时的 409。
var errPlatformExists = conflict("Platform already exists")

// errPlatformInUse 是平台仍被任意用户的绑定引用时的 409，不透露引用数量与用户。
var errPlatformInUse = conflict("Platform is in use by one or more accounts")

// listPlatforms 按创建时间从新到旧分页返回平台及总数。
func (s *server) listPlatforms(w http.ResponseWriter, r *http.Request, _ store.User) error {
	limit, offset, err := pagination(parseQuery(r.URL.RawQuery), defaultPlatformLimit)
	if err != nil {
		return err
	}
	platforms, total, err := s.store.ListPlatforms(r.Context(), limit, offset)
	if err != nil {
		return err
	}
	view := platformListView{Platforms: make([]platformView, 0, len(platforms)), Total: total}
	for _, p := range platforms {
		view.Platforms = append(view.Platforms, newPlatformView(p))
	}
	s.writeJSON(w, r, http.StatusOK, view)
	return nil
}

// getPlatform 返回指定平台。
func (s *server) getPlatform(w http.ResponseWriter, r *http.Request, _ store.User) error {
	p, err := s.platformByID(r, r.PathValue("id"))
	if err != nil {
		return err
	}
	s.writeJSON(w, r, http.StatusOK, newPlatformView(p))
	return nil
}

// createPlatform 创建名称未被占用的平台。
func (s *server) createPlatform(w http.ResponseWriter, r *http.Request, _ store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body, requiredString{"name", platformNameMessage})
	if err != nil {
		return err
	}
	name := values[0]
	_, err = s.store.PlatformByName(r.Context(), name)
	switch {
	case err == nil:
		return errPlatformExists
	case !errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("create platform: %w", err)
	}
	p, err := s.store.CreatePlatform(r.Context(), name)
	if errors.Is(err, store.ErrConflict) {
		return errPlatformExists
	}
	if err != nil {
		return fmt.Errorf("create platform: %w", err)
	}
	s.writeJSON(w, r, http.StatusCreated, newPlatformView(p))
	return nil
}

// renamePlatform 修改平台名称，未提供 name 时不写库并返回当前平台。
func (s *server) renamePlatform(w http.ResponseWriter, r *http.Request, _ store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	name, hasName := body.stringField("name")
	if !hasName && body.has("name") {
		return badRequest(platformNameMessage)
	}
	id := r.PathValue("id")
	current, err := s.platformByID(r, id)
	if err != nil {
		return err
	}
	if !hasName {
		s.writeJSON(w, r, http.StatusOK, newPlatformView(current))
		return nil
	}
	if name != current.Name {
		other, err := s.store.PlatformByName(r.Context(), name)
		switch {
		case err == nil && other.ID != current.ID:
			return errPlatformExists
		case err != nil && !errors.Is(err, store.ErrNotFound):
			return fmt.Errorf("rename platform: %w", err)
		}
	}
	p, err := s.store.RenamePlatform(r.Context(), id, name)
	switch {
	case errors.Is(err, store.ErrConflict):
		return errPlatformExists
	case errors.Is(err, store.ErrNotFound):
		return errPlatformNotFound
	case err != nil:
		return fmt.Errorf("rename platform: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, newPlatformView(p))
	return nil
}

// deletePlatform 删除没有任何绑定引用的平台，仍被引用时返回 409。
func (s *server) deletePlatform(w http.ResponseWriter, r *http.Request, _ store.User) error {
	err := s.store.DeletePlatform(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return errPlatformNotFound
	case errors.Is(err, store.ErrInUse):
		return errPlatformInUse
	case err != nil:
		return fmt.Errorf("delete platform: %w", err)
	}
	writeEmpty(w, http.StatusNoContent)
	return nil
}

// platformByID 读取平台，不存在时返回 404。
func (s *server) platformByID(r *http.Request, id string) (store.Platform, error) {
	p, err := s.store.PlatformByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Platform{}, errPlatformNotFound
	}
	if err != nil {
		return store.Platform{}, fmt.Errorf("find platform: %w", err)
	}
	return p, nil
}
