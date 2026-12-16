// Package plugin is the entry skill as people install it: an Agent Plugins
// 1.0 plugin that holds every instruction agents follow with Redpact. The
// binary embeds the same files so the agents Redpact starts itself load the
// skill of their own version.
package plugin

import "embed"

// Files is the plugin folder: both manifests and skills/.
//
//go:embed plugin.json .claude-plugin skills
var Files embed.FS
