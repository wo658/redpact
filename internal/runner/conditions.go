package runner

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// conditions is what decides a test's result besides the code and the
// command. A field added here makes every earlier result another condition's.
type conditions struct {
	Dir string
	// Env is what the test sets, Passed what reaches it from the caller.
	Env    map[string]string
	Passed []string
	Uses   []string
	// Services is how the project defines what the test uses.
	Services  string
	Locals    map[string]string
	Workspace *config.Workspace
}

// Conditions is a digest of what decides def's result in the worktree at root
// besides the code, the command and the workspace, given the caller's env.
// contained is whether it runs in a workspace container.
func (s Tester) Conditions(ctx context.Context, root string, def config.Def, contained bool, env []string) string {
	// Values that cannot be read fail the test before it runs.
	locals, _ := s.locals(ctx, root)
	return s.conditions(ctx, root, def, contained, nil, env, locals)
}

func (s Tester) conditions(ctx context.Context, root string, def config.Def, contained bool, ws *config.Workspace, env []string, locals map[string]string) string {
	// As in run: a container has its own tools, the host the caller's.
	passed := evidence.DecidingEnv(env, def.Env.Passthrough)
	if contained {
		passed = evidence.PickEnv(env, def.Env.Passthrough)
	}
	c := conditions{Dir: def.Dir, Env: def.Env.Set, Passed: passed, Uses: def.Uses, Locals: locals}
	slices.Sort(c.Passed)
	if len(def.Uses) > 0 && s.Services != nil {
		// Services that cannot be described cannot start either.
		c.Services, _ = s.Services.Describe(ctx, root, def.Uses)
	}
	if ws != nil {
		// How long its containers live does not change what runs in them.
		place := *ws
		place.Keep, place.Idle = "", 0
		c.Workspace = &place
	}
	data, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	var key []byte
	if s.Key != nil {
		key = s.Key()
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}
