package controllers

import (
	"reflect"
	"slices"

	"magpie/internal/domain"

	"github.com/bwees/gusset/web"
)

const (
	// roomAdmins gets every event that is not personal.
	roomAdmins web.Room = "admins"
	// roomRequests is for the users who see the requests of all users.
	roomRequests web.Room = "requests"
)

func userRoom(id domain.UserID) web.Room { return web.Room("user:" + id) }

// sessionRoom has the connections of one browser, because the end of a session must not end the other ones.
func sessionRoom(tokenHash string) web.Room { return web.Room("session:" + tokenHash) }

func titleRoom(id domain.TitleID) web.Room { return web.Room("title:" + id) }

// searchRoom is for an admin. A file manager uses searchTitleRoom, because the title decides who sees a search.
func searchRoom(id domain.SearchID) web.Room { return web.Room("search:" + id) }

func searchTitleRoom(id domain.SearchID, title domain.TitleID) web.Room {
	return searchRoom(id) + "/" + web.Room(title)
}

// audience is who gets an event besides the admins. An event that names a user goes to this user, and each other
// event goes to the users who see its title. An event of a request also goes to the users who see all requests.
func audience(event any) []web.Room {
	s := scopeOf(event)
	if s.recipient != "" {
		return []web.Room{userRoom(s.recipient)}
	}
	rooms := []web.Room{roomAdmins}
	for _, user := range s.users {
		rooms = append(rooms, userRoom(user))
	}
	if len(s.requests) > 0 {
		rooms = append(rooms, roomRequests)
	}
	if len(s.users) > 0 {
		return rooms
	}
	for _, title := range s.titles {
		rooms = append(rooms, titleRoom(title))
	}
	return rooms
}

// searchers is who gets the results of an interactive search: the connections that watch it.
func searchers(event any) []web.Room {
	s := scopeOf(event)
	var rooms []web.Room
	for _, search := range s.searches {
		rooms = append(rooms, searchRoom(search))
		for _, title := range s.titles {
			rooms = append(rooms, searchTitleRoom(search, title))
		}
	}
	return rooms
}

// scope is what an event is about, found from the domain ID fields of its payload.
type scope struct {
	// recipient is set for a domain.Personal payload, which only that user may see.
	recipient domain.UserID
	users     []domain.UserID
	requests  []domain.RequestID
	titles    []domain.TitleID
	searches  []domain.SearchID
}

// Payloads are flat api structs; the limit only guards against unexpected self-references.
const maxScopeDepth = 4

var (
	userIDType    = reflect.TypeFor[domain.UserID]()
	requestIDType = reflect.TypeFor[domain.RequestID]()
	titleIDType   = reflect.TypeFor[domain.TitleID]()
	searchIDType  = reflect.TypeFor[domain.SearchID]()
)

func scopeOf(payload any) scope {
	var s scope
	if personal, ok := payload.(domain.Personal); ok {
		s.recipient = personal.Recipient()
	}
	s.collect(reflect.ValueOf(payload), 0)
	return s
}

func (s *scope) collect(v reflect.Value, depth int) {
	if !v.IsValid() || depth > maxScopeDepth {
		return
	}
	switch v.Type() {
	case userIDType:
		s.users = appendID(s.users, domain.UserID(v.String()))
		return
	case requestIDType:
		s.requests = appendID(s.requests, domain.RequestID(v.String()))
		return
	case titleIDType:
		s.titles = appendID(s.titles, domain.TitleID(v.String()))
		return
	case searchIDType:
		s.searches = appendID(s.searches, domain.SearchID(v.String()))
		return
	}

	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			s.collect(v.Elem(), depth+1)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				s.collect(v.Field(i), depth+1)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			s.collect(v.Index(i), depth+1)
		}
	}
}

func appendID[T domain.ID](ids []T, id T) []T {
	if id == "" || slices.Contains(ids, id) {
		return ids
	}
	return append(ids, id)
}
