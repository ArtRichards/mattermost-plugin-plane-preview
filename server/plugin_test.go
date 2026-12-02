package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
)

const channel = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
const uuid1 = "9aa89458-aabc-4774-83d9-ff3c28885a74"
const uuid2 = "a232a928-29ae-4566-aab9-6dc1555b0104"

func TestConfiguration(t *testing.T) {
	s := settings{PlaneURL: "https://plane.example.org", Workspace: "demo", APIKey: "test", ChannelIDs: channel}
	if _, err := configure(s); err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"http://plane.example.org", "https://user@plane.example.org", "https://plane.example.org/api"} {
		bad := s
		bad.PlaneURL = origin
		if _, err := configure(bad); err == nil {
			t.Errorf("accepted %s", origin)
		}
	}
	if c, err := configure(settings{}); err != nil || len(c.channels) != 0 {
		t.Fatal("blank configuration must be inert")
	}
}

func TestReferences(t *testing.T) {
	c := &configuration{host: "plane.example.org", workspace: "demo"}
	base := "https://plane.example.org/demo/"
	good := base + "browse/DEMO-42/"
	message := strings.Join([]string{
		"`" + base + "browse/DEMO-99/`", "https://plane.example.org.evil.example/demo/browse/DEMO-1/",
		"https://plane.example.org@evil.example/demo/browse/DEMO-1/", "https://plane.example.org/other/browse/DEMO-2/",
		"https://evil.example/?url=" + good, "https://plane.example.org/demo/browse/%2e%2e/",
		good + "?view=full", "[same](" + good + ")", base + "projects/" + uuid1 + "/issues/" + uuid2 + "/",
		"[third](" + base + "browse/DEMO-3/#comment)", base + "browse/DEMO-4/",
	}, " ")
	want := []string{"work-items/DEMO-42", "projects/" + uuid1 + "/work-items/" + uuid2, "work-items/DEMO-3"}
	if got := references(message, c); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestPreviewLifecycle(t *testing.T) {
	var requests atomic.Int32
	var redirected atomic.Bool
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/redirect-target" {
			redirected.Store(true)
			return
		}
		if r.Header.Get("X-API-Key") != "test" || r.Method != "GET" || r.URL.Query().Get("expand") != "project,state,assignees" {
			t.Error("unexpected API request")
		}
		switch r.URL.Path {
		case "/api/v1/workspaces/demo/work-items/DEMO-42/":
			fmt.Fprint(w, `{"name":"Release checklist","sequence_id":42,"priority":"high","project":{"identifier":"DEMO"},"state":{"name":"Ready"},"assignees":[{"display_name":"Sam"}]}`)
		case "/api/v1/workspaces/demo/work-items/DEMO-1/":
			http.Redirect(w, r, "/redirect-target", http.StatusTemporaryRedirect)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer s.Close()
	client := s.Client()
	client.CheckRedirect = refuseRedirect
	p := &Plugin{client: client}
	cfg, err := configure(settings{PlaneURL: s.URL, Workspace: "demo", APIKey: "test", ChannelIDs: channel})
	if err != nil {
		t.Fatal(err)
	}
	p.config.Store(cfg)
	link := s.URL + "/demo/browse/DEMO-42/"
	post := &model.Post{ChannelId: channel, Message: link}
	got, why := p.MessageWillBePosted(nil, post)
	if why != "" || got == nil || got.Message != link || got.Type != "" {
		t.Fatal("original post lost")
	}
	cards := got.Attachments()
	if len(cards) != 1 || cards[0].TitleLink != link || cards[0].Title != "DEMO-42 · Release checklist" || len(cards[0].Fields) != 3 || cards[0].Fields[2].Value != "Sam" {
		t.Fatalf("invalid card %#v", cards)
	}
	other := &model.MessageAttachment{Title: "Other integration"}
	edited := post.Clone()
	edited.AddProp(model.PostPropsAttachments, append(edited.Attachments(), other))
	edited.Message = "removed the link"
	p.MessageWillBeUpdated(nil, edited, post)
	if len(edited.Attachments()) != 1 || edited.Attachments()[0].Title != other.Title || edited.GetProp(ownerProp) != nil {
		t.Fatal("edit left a stale card or lost another attachment")
	}
	unlisted := &model.Post{ChannelId: "other", Message: link}
	if out, _ := p.MessageWillBePosted(nil, unlisted); out != nil || requests.Load() != 1 {
		t.Fatal("queried Plane outside channel list")
	}
	for _, n := range []string{"1", "2"} {
		bad := &model.Post{ChannelId: channel, Message: s.URL + "/demo/browse/DEMO-" + n + "/"}
		if out, reason := p.MessageWillBePosted(nil, bad); out != nil || reason != "" {
			t.Fatal("lookup failure must preserve post")
		}
	}
	if redirected.Load() {
		t.Fatal("followed redirect with credential")
	}
}
