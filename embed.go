// Package redpact holds the plugins Redpact's agents load. It sits at the
// root because go:embed reaches only below its own folder, while plugin/ is
// what plugin directories take as it is and refuse when it holds code. The
// binary embeds the same files people install, so the agents Redpact starts
// itself load the skill of their own version.
package redpact

import "embed"

const (
	// EntryPlugin is the folder in Plugins of the entry skill as people
	// install it: an Agent Plugins 1.0 plugin that holds every instruction
	// agents follow with Redpact.
	EntryPlugin = "plugin"
	// MergePlugin is the folder in Plugins of the plugin Redpact's merge
	// agent loads: one skill per situation, so the agent reads only the one
	// it is in. People's agents never see it.
	MergePlugin = "merge-plugin"
)

// Plugins holds both plugin folders, without what only plugin directories
// show: the README and the icon.
//
//go:embed plugin/plugin.json plugin/.claude-plugin/plugin.json plugin/skills all:merge-plugin
var Plugins embed.FS
