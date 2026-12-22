// Package plugin is the entry skill as people install it: an Agent Plugins
// 1.0 plugin that holds every instruction agents follow with Redpact. The
// binary embeds the same files so the agents Redpact starts itself load the
// skill of their own version.
package plugin

import "embed"

// Merge is the folder in Files of the plugin Redpact's merge agent loads:
// one skill per situation, so the agent reads only the one it is in. People's
// agents never see it, since their plugin is the folder above.
const Merge = "merge"

// Files is the plugin folder: both manifests, skills/ and the merge agent's
// own plugin.
//
//go:embed plugin.json .claude-plugin skills all:merge
var Files embed.FS
