package main

import (
	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/merge"
	"github.com/wo658/redpact/internal/store"
)

// mergeManager wires these together; this names the port a mismatch
// breaks.
var (
	_ agent.Executor = agent.CLI{}
	_ agent.Store    = store.Store{}
	_ merge.Git      = git.CLI{}
	_ merge.Agents   = (*agent.Launcher)(nil)
)
