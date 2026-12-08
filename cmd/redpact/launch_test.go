package main

import (
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/launch"
	"github.com/wo658/redpact/internal/merge"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/store"
)

// mergeManager wires these together; this names the port a mismatch
// breaks.
var (
	_ launch.Executor = proc.Agents{}
	_ launch.Store    = store.Store{}
	_ merge.Git       = git.CLI{}
	_ merge.Agents    = (*launch.Service)(nil)
)
