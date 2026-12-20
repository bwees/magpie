//go:build jellyfin

// Package jellyfintest runs a real Jellyfin server in a container for live tests. Run them with
// `mise run test:jellyfin`. They need Docker, or Podman with DOCKER_HOST set to its socket. Podman without a
// systemd user session can't run the image's health check: set MAGPIE_JELLYFIN_IMAGE to a copy of the
// image built with HEALTHCHECK NONE.
package jellyfintest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	defaultImage = "docker.io/jellyfin/jellyfin:12.4"
	imageEnv     = "MAGPIE_JELLYFIN_IMAGE"
	port         = "8096/tcp"
	startTimeout = 3 * time.Minute
	// startedLog is the line Jellyfin logs once it answers API calls.
	startedLog = "Startup complete"

	adminName     = "root"
	adminPassword = "root-password"
	// clientAuthorization identifies the test client when it signs in.
	clientAuthorization = `MediaBrowser Client="magpie-test", Device="test", DeviceId="magpie-test", Version="1"`
	tokenAuthorization  = `MediaBrowser Token="%s"`

	// libraryDelaySeconds makes Jellyfin scan a reported folder at once, instead of after a minute.
	libraryDelaySeconds = 1

	scanTaskKey = "RefreshLibrary"
	idleState   = "Idle"
)

// Server is a running Jellyfin with its startup wizard done and an API key for Magpie.
type Server struct {
	URL    string
	APIKey string
	t      *testing.T
	admin  string
	token  string
}

// Start runs Jellyfin with media mounted at the same path inside the container, so Jellyfin and Magpie
// see the same file paths.
func Start(t *testing.T, media string) *Server {
	t.Helper()
	ctx := context.Background()
	image := cmp.Or(os.Getenv(imageEnv), defaultImage)
	c, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts(port),
		testcontainers.WithWaitStrategy(wait.ForLog(startedLog).WithStartupTimeout(startTimeout)),
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) { hc.Binds = []string{media + ":" + media} }),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start Jellyfin: %v", err)
	}
	endpoint, err := c.PortEndpoint(ctx, port, "http")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{URL: endpoint, t: t}
	s.setUp()
	return s
}

func (s *Server) setUp() {
	s.t.Helper()
	s.send(http.MethodPost, "/Startup/Configuration", nil, map[string]string{"UICulture": "en-US", "MetadataCountryCode": "US", "PreferredMetadataLanguage": "en"}, nil)
	s.send(http.MethodGet, "/Startup/User", nil, nil, nil)
	s.send(http.MethodPost, "/Startup/User", nil, map[string]string{"Name": adminName, "Password": adminPassword}, nil)
	s.send(http.MethodPost, "/Startup/Complete", nil, nil, nil)

	var auth struct {
		AccessToken string `json:"AccessToken"`
		User        struct {
			ID string `json:"Id"`
		} `json:"User"`
	}
	s.send(http.MethodPost, "/Users/AuthenticateByName", nil, map[string]string{"Username": adminName, "Pw": adminPassword}, &auth)
	s.token, s.admin = auth.AccessToken, auth.User.ID

	s.send(http.MethodPost, "/Auth/Keys", url.Values{"app": {"magpie"}}, nil, nil)
	var keys struct {
		Items []struct {
			AccessToken string `json:"AccessToken"`
		} `json:"Items"`
	}
	s.send(http.MethodGet, "/Auth/Keys", nil, nil, &keys)
	if len(keys.Items) == 0 {
		s.t.Fatal("Jellyfin made no API key")
	}
	s.APIKey = keys.Items[0].AccessToken

	var config map[string]any
	s.send(http.MethodGet, "/System/Configuration", nil, nil, &config)
	config["LibraryMonitorDelay"], config["LibraryUpdateDuration"] = libraryDelaySeconds, libraryDelaySeconds
	s.send(http.MethodPost, "/System/Configuration", nil, config, nil)
}

// AddLibrary adds a library of a collection type (movies, tvshows) over one folder.
func (s *Server) AddLibrary(name, collectionType, path string) {
	s.t.Helper()
	query := url.Values{"name": {name}, "collectionType": {collectionType}, "paths": {path}, "refreshLibrary": {"false"}}
	s.send(http.MethodPost, "/Library/VirtualFolders", query, map[string]any{"LibraryOptions": map[string]any{"EnableRealtimeMonitor": false}}, nil)
}

// AddUser creates a Jellyfin user and returns its ID.
func (s *Server) AddUser(name, password string) string {
	s.t.Helper()
	var user struct {
		ID string `json:"Id"`
	}
	s.send(http.MethodPost, "/Users/New", nil, map[string]string{"Name": name, "Password": password}, &user)
	return user.ID
}

// item is a movie, series or episode as Jellyfin lists it.
type item struct {
	ID   string   `json:"Id"`
	Path string   `json:"Path"`
	Tags []string `json:"Tags"`
}

// ReplaceAllMetadata refreshes the movie or series at path as "Replace all metadata" does, and waits until
// Jellyfin saved the item again.
func (s *Server) ReplaceAllMetadata(path string) {
	s.t.Helper()
	id := s.itemID(path)
	before := s.etag(id)
	query := url.Values{"MetadataRefreshMode": {"FullRefresh"}, "ImageRefreshMode": {"FullRefresh"}, "ReplaceAllMetadata": {"true"}}
	s.send(http.MethodPost, "/Items/"+id+"/Refresh", query, nil, nil)
	s.await("a refresh of "+path, func() bool { return s.etag(id) != before })
}

func (s *Server) etag(id string) string {
	s.t.Helper()
	var item struct {
		Etag string `json:"Etag"`
	}
	s.send(http.MethodGet, "/Items/"+id, url.Values{"userId": {s.admin}}, nil, &item)
	return item.Etag
}

func (s *Server) itemID(path string) string {
	s.t.Helper()
	for _, item := range s.items(url.Values{"IncludeItemTypes": {"Movie,Series"}}) {
		if item.Path == path {
			return item.ID
		}
	}
	s.t.Fatalf("Jellyfin has no item at %s", path)
	return ""
}

func (s *Server) await(what string, done func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(time.Second)
	}
	s.t.Fatalf("Jellyfin did not finish %s", what)
}

// Visible lists the movies, series and episodes the user sees, by path.
func (s *Server) Visible(user string) []string {
	s.t.Helper()
	paths := []string{}
	for _, item := range s.items(url.Values{"userId": {user}, "IncludeItemTypes": {"Movie,Series,Episode"}}) {
		paths = append(paths, item.Path)
	}
	slices.Sort(paths)
	return paths
}

// Latest lists the paths of the user's newest items on the home screen.
func (s *Server) Latest(user string) []string {
	s.t.Helper()
	var items []item
	s.send(http.MethodGet, "/Items/Latest", url.Values{"userId": {user}, "Fields": {"Path"}}, nil, &items)
	paths := []string{}
	for _, item := range items {
		paths = append(paths, item.Path)
	}
	slices.Sort(paths)
	return paths
}

// Tags returns the tags of the movie or series at path, and false while Jellyfin has no such item.
func (s *Server) Tags(path string) ([]string, bool) {
	s.t.Helper()
	for _, item := range s.items(url.Values{"IncludeItemTypes": {"Movie,Series"}}) {
		if item.Path == path {
			return item.Tags, true
		}
	}
	return nil, false
}

// AllowedTags returns the user's allowed tags.
func (s *Server) AllowedTags(user string) []string {
	s.t.Helper()
	var account struct {
		Policy struct {
			AllowedTags []string `json:"AllowedTags"`
		} `json:"Policy"`
	}
	s.send(http.MethodGet, "/Users/"+user, nil, nil, &account)
	return account.Policy.AllowedTags
}

// AwaitItem waits until Jellyfin has a movie or series at path.
func (s *Server) AwaitItem(path string) {
	s.t.Helper()
	s.await("an item at "+path, func() bool {
		_, ok := s.Tags(path)
		return ok
	})
}

// Scan rescans every library and waits until the scan, with its metadata fetch, is done.
func (s *Server) Scan(paths ...string) {
	s.t.Helper()
	s.StartScan(paths...)
	s.AwaitScan()
}

// StartScan rescans every library and returns once Jellyfin has an item at each path, while it may still
// fetch their metadata.
func (s *Server) StartScan(paths ...string) {
	s.t.Helper()
	s.send(http.MethodPost, "/Library/Refresh", nil, nil, nil)
	for _, path := range paths {
		s.AwaitItem(path)
	}
}

// AwaitScan waits until no library scan runs.
func (s *Server) AwaitScan() {
	s.t.Helper()
	s.await("the library scan", func() bool {
		var tasks []scheduledTask
		s.send(http.MethodGet, "/ScheduledTasks", nil, nil, &tasks)
		return !slices.ContainsFunc(tasks, func(task scheduledTask) bool { return task.Key == scanTaskKey && task.State != idleState })
	})
}

// AwaitTag waits until the movie or series at path has tag.
func (s *Server) AwaitTag(path, tag string) {
	s.t.Helper()
	s.await("tag "+tag+" on "+path, func() bool {
		tags, _ := s.Tags(path)
		return slices.Contains(tags, tag)
	})
}

type scheduledTask struct {
	Key   string `json:"Key"`
	State string `json:"State"`
}

func (s *Server) items(query url.Values) []item {
	s.t.Helper()
	query.Set("Recursive", "true")
	query.Set("Fields", "Path,Tags")
	var page struct {
		Items []item `json:"Items"`
	}
	s.send(http.MethodGet, "/Items", query, nil, &page)
	return page.Items
}

func (s *Server) send(method, path string, query url.Values, body, into any) {
	s.t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			s.t.Fatal(err)
		}
	}
	target := strings.TrimSuffix(s.URL, "/") + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequest(method, target, &payload)
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	auth := clientAuthorization
	if s.token != "" {
		auth = fmt.Sprintf(tokenAuthorization, s.token)
	}
	req.Header.Set("Authorization", auth)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= http.StatusBadRequest {
		s.t.Fatalf("%s %s = %s: %s", method, path, resp.Status, raw)
	}
	if into != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, into); err != nil {
			s.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}
