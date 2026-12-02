# Plane Work Item Previews for Mattermost (beta)

Paste a Plane work item link into a configured Mattermost channel to show its key, title, status, priority, and assignees beneath the message. The title opens the ticket in Plane.

> [!WARNING]
> **This beta has no per-user Plane permission checks.** Anyone who can post in an enabled channel can preview a ticket the shared Plane account can read, even if the person posting the link cannot open that ticket in Plane. Everyone who can read the Mattermost post can see the card, including future channel members and people without a Plane account.

Enable the plugin only in channels whose members may see details from every project the shared account can read. Opening the ticket itself still requires access in Plane.

Mattermost saves each card with the post. Revoking Plane access or changing the ticket leaves previously posted details visible. Editing the message text fetches its previews again, and removing the link from the message removes its card while the plugin is enabled.

## Install

1. Download the bundle from the [GitHub beta release](https://github.com/ArtRichards/mattermost-plugin-plane-preview/releases/tag/v0.1.0) or build it from source.
2. Open **System Console → Plugin Management**, upload `plane-preview-0.1.0.tar.gz`, and enable **Plane Work Item Previews**.
3. In Plane, give a dedicated account guest membership in each project whose ticket details may appear in chat. Generate an API key for that account.
4. Open **System Console → Plugins → Plane Work Item Previews**, enter the settings below, and save.
5. Paste a link to a readable work item into an allowed channel.

| Setting | Value |
|---|---|
| Plane URL | HTTPS origin serving both Plane links and its v1 API, such as `https://plane.example.org` |
| Workspace slug | Workspace path segment, such as `demo` |
| Plane API key | Dedicated account's key, stored in the Mattermost server's secret plugin setting |
| Allowed channel IDs | Comma- or whitespace-separated IDs from channel info. An empty list turns previews off. |

The binary uses the configured HTTPS origin for every lookup and refuses redirects. The public source and bundle contain no deployment settings. Mattermost's server configuration and its backups contain the configured key.

## Supported links and behavior

- Short ticket links such as `https://plane.example.org/demo/browse/APP-42/`.
- Project links ending in `/projects/<project-uuid>/issues/<item-uuid>/` or `/projects/<project-uuid>/work-items/<item-uuid>/`.
- Ordinary pasted URLs and Markdown links, including links with query strings and fragments. The card links to the canonical ticket. Code spans and code blocks stay literal.
- Up to three distinct link lookups per post with a shared 2.5-second deadline. A missing ticket, permission error, or Plane outage leaves the original message usable.
- New messages and text edits in configured channels are eligible. Posts with existing integration cards keep their existing presentation.

## Build and verify

Use Go 1.26 or later, Make, Python 3, and tar. Run the following in the repository root.

```sh
make test
go vet ./...
make dist
```

The archive in `dist/` contains the manifest, license, and Go server binaries for Linux amd64 and arm64. The release was exercised with Mattermost Team Edition 12.0.1 and Plane Community Edition 1.4.3 on Linux amd64. Disabling the plugin stops new previews. Existing snapshots remain part of their posts.

The manifest follows the Mattermost GitHub and Jira plugins' settings and executable conventions. [GitHub plugin](https://github.com/mattermost/mattermost-plugin-github/blob/v3.0.0/plugin.json) · [Jira plugin](https://github.com/mattermost/mattermost-plugin-jira/blob/master/plugin.json)

Licensed under [Apache 2.0](LICENSE).
