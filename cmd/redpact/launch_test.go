package main

import (
	"github.com/wo658/redpact/internal/app/launch"
	"github.com/wo658/redpact/internal/app/merge"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/proc"
	"github.com/wo658/redpact/internal/infra/store"
)

// mergeManager wires these together; this names the port a mismatch
// breaks.
var (
	_ launch.Executor = proc.Agents{}
	_ launch.Store    = store.Store{}
	_ merge.Git       = git.CLI{}
	_ merge.Agents    = (*launch.Service)(nil)
)
