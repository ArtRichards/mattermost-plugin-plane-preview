package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const ownerProp = "plane_preview_links"

type settings struct {
	PlaneURL, Workspace, APIKey, ChannelIDs string
}

type configuration struct {
	origin, host, workspace, key string
	channels                     map[string]bool
}

var slugPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func configure(s settings) (*configuration, error) {
	c := &configuration{channels: map[string]bool{}}
	for _, id := range strings.FieldsFunc(s.ChannelIDs, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if !model.IsValidId(id) {
			return nil, fmt.Errorf("invalid Mattermost channel ID")
		}
		c.channels[id] = true
	}
	if len(c.channels) == 0 {
		return c, nil
	}
	u, err := url.Parse(strings.TrimSpace(s.PlaneURL))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.Trim(u.EscapedPath(), "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("Plane URL must be an HTTPS origin")
	}
	c.workspace, c.key = strings.TrimSpace(s.Workspace), strings.TrimSpace(s.APIKey)
	if !slugPattern.MatchString(c.workspace) || c.key == "" {
		return nil, fmt.Errorf("configure the workspace slug and API key")
	}
	c.host = strings.ToLower(u.Host)
	c.origin = "https://" + c.host
	return c, nil
}

type Plugin struct {
	plugin.MattermostPlugin
	config atomic.Pointer[configuration]
	client *http.Client
}

func (p *Plugin) OnConfigurationChange() error {
	var s settings
	if err := p.API.LoadPluginConfiguration(&s); err != nil {
		p.config.Store(nil)
		return err
	}
	c, err := configure(s)
	p.config.Store(c)
	return err
}

func (p *Plugin) MessageWillBePosted(_ *plugin.Context, post *model.Post) (*model.Post, string) {
	return p.decorate(post, nil), ""
}

func (p *Plugin) MessageWillBeUpdated(_ *plugin.Context, post, old *model.Post) (*model.Post, string) {
	if post.Message == old.Message {
		return post, ""
	}
	p.decorate(post, old)
	return post, ""
}

func (p *Plugin) decorate(post, old *model.Post) *model.Post {
	// Keep attachments from other integrations intact if one enriched the same post.
	changed := false
	var kept []*model.MessageAttachment
	if old != nil && old.GetProp(ownerProp) != nil {
		owned, _ := old.GetProp(ownerProp).(string)
		links := strings.Fields(owned)
		for _, a := range post.Attachments() {
			if a == nil || a.Footer != "Plane" || !slices.Contains(links, a.TitleLink) {
				kept = append(kept, a)
			}
		}
		if len(kept) == 0 && post.GetProp(model.PostPropsAttachments) != nil {
			post.DelProp(model.PostPropsAttachments)
		} else if len(kept) > 0 {
			post.AddProp(model.PostPropsAttachments, kept)
		}
		if post.GetProp(ownerProp) != nil {
			post.DelProp(ownerProp)
		}
		changed = true
	}
	c := p.config.Load()
	if c != nil && c.channels[post.ChannelId] && post.Type == "" && (changed || post.GetProp(model.PostPropsAttachments) == nil) && strings.Contains(strings.ToLower(post.Message), c.host) {
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		defer cancel()
		var links []string
		for _, ref := range references(post.Message, c) {
			card, err := fetch(ctx, p.client, c, ref)
			if err != nil {
				continue
			}
			if slices.Contains(links, card.TitleLink) {
				continue
			}
			links = append(links, card.TitleLink)
			kept = append(kept, card)
		}
		if len(links) != 0 {
			post.AddProp(model.PostPropsAttachments, kept)
			post.AddProp(ownerProp, strings.Join(links, " "))
			changed = true
		}
	}
	if changed {
		return post
	}
	return nil
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func main() {
	client := &http.Client{CheckRedirect: refuseRedirect}
	plugin.ClientMain(&Plugin{client: client})
}
