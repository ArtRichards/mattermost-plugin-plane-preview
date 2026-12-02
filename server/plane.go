package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/markdown"
)

var (
	keyPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*-[1-9][0-9]*$`)
	uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func references(message string, c *configuration) []string {
	var refs []string
	seen := map[string]bool{}
	markdown.Inspect(message, func(node any) bool {
		if len(refs) == 3 {
			return false
		}
		var raw string
		switch n := node.(type) {
		case *markdown.Autolink:
			raw = n.Destination()
		case *markdown.InlineLink:
			raw = n.Destination()
		case *markdown.ReferenceLink:
			raw = n.Destination()
		case *markdown.InlineImage, *markdown.ReferenceImage:
			return false
		default:
			return true
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, c.host) || u.User != nil {
			return false
		}
		parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.EscapedPath(), "/"), "/"), "/")
		var ref string
		switch {
		case len(parts) == 3 && parts[0] == c.workspace && parts[1] == "browse" && keyPattern.MatchString(parts[2]):
			ref = "work-items/" + strings.ToUpper(parts[2])
		case len(parts) == 5 && parts[0] == c.workspace && parts[1] == "projects" && uuidPattern.MatchString(parts[2]) && (parts[3] == "issues" || parts[3] == "work-items") && uuidPattern.MatchString(parts[4]):
			ref = "projects/" + parts[2] + "/work-items/" + parts[4]
		default:
			return false
		}
		if !seen[ref] {
			refs = append(refs, ref)
			seen[ref] = true
		}
		return false
	})
	return refs
}

type workItem struct {
	Name      string
	Sequence  int `json:"sequence_id"`
	Priority  string
	Project   struct{ Identifier string }
	State     struct{ Name string }
	Assignees []struct {
		Name string `json:"display_name"`
	}
}

func fetch(ctx context.Context, client *http.Client, c *configuration, ref string) (*model.MessageAttachment, error) {
	endpoint := c.origin + "/api/v1/workspaces/" + c.workspace + "/" + ref + "/?fields=name,sequence_id,priority,project,state,assignees&expand=project,state,assignees"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", c.key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Plane returned %d", resp.StatusCode)
	}
	var item workItem
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&item); err != nil {
		return nil, err
	}
	key := item.Project.Identifier + "-" + strconv.Itoa(item.Sequence)
	if !keyPattern.MatchString(key) || strings.TrimSpace(item.Name) == "" {
		return nil, fmt.Errorf("incomplete work item")
	}
	title := key + " · " + item.Name
	card := &model.MessageAttachment{Title: title, Fallback: title, TitleLink: c.origin + "/" + c.workspace + "/browse/" + key + "/", Footer: "Plane", Color: "#5865F2"}
	var names []string
	for _, person := range item.Assignees {
		if person.Name != "" {
			names = append(names, person.Name)
		}
	}
	assignees := strings.Join(names, ", ")
	if assignees == "" {
		assignees = "Unassigned"
	}
	for _, field := range [][2]string{{"Status", item.State.Name}, {"Priority", item.Priority}, {"Assignee", assignees}} {
		if field[1] != "" {
			card.Fields = append(card.Fields, &model.MessageAttachmentField{Title: field[0], Value: field[1], Short: true})
		}
	}
	return card, nil
}
