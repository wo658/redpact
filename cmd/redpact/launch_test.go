package main

import (
	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/store"
)

// mergeManager wires these together; this names the port a mismatch
// breaks.
var (
	_ agent.Executor     = agent.CLI{}
	_ agent.Store        = store.Store{}
	_ report.MergeGit    = git.CLI{}
	_ report.MergeAgents = (*agent.Launcher)(nil)
)
