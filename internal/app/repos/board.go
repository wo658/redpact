package repos

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/app/memo"
	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
)

// boardReaders bounds the checkouts a board reads at once. Each read is a
// few git processes; more at once only queues them behind the CPU.
const boardReaders = 8

// CacheBoard makes boards reuse what git answered about a checkout for up
// to ttl, and share reads that overlap: History and the inbox ask for the
// same boards at once. Agent states are still worked out afresh. Call it
// before the service is used.
func (s *Service) CacheBoard(ttl time.Duration) {
	s.boardReads = memo.New(s.now, ttl)
}

// Heard drops what boards kept when an event says a checkout changed, so a
// client that refreshes on it sees the change. It suits events.Bus.Before.
func (s *Service) Heard(e evidence.Event) {
	if s.boardReads == nil {
		return
	}
	switch e.Type {
	case evidence.RunQueued, evidence.RunStarted, evidence.RunFinished,
		evidence.ReportUpdated, evidence.MergeState, evidence.AgentFinished,
		evidence.CheckoutChanged:
		s.boardReads.Forget()
	}
}

// read is one board entry's answer: an item or why it could not be read.
type read struct {
	item board.Item
	err  error
}

// items reads the checkouts' places on the board at once, at most
// boardReaders at a time, and answers in the checkouts' order.
func (s *Service) items(ctx context.Context, cs []evidence.Checkout, base string) []read {
	out := make([]read, len(cs))
	slots := make(chan struct{}, boardReaders)
	var wg sync.WaitGroup
	for i, c := range cs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			it, err := s.item(ctx, c, base)
			out[i] = read{item: it, err: err}
		}()
	}
	wg.Wait()
	return out
}

// item reads one checkout's place on its repository's board.
func (s *Service) item(ctx context.Context, c evidence.Checkout, base string) (board.Item, error) {
	g, err := s.gitOf(ctx, c.Path, base)
	if err != nil {
		return board.Item{}, err
	}
	agentID := ""
	if s.Agents != nil {
		agentID = s.Agents.Running(c.ID)
	}
	it := board.NewItem(c, base, g.commits, g.working)
	it.Files = slices.Clone(g.files)
	// Merged by git, whoever merged it. A branch whose start cannot be read
	// is not claimed merged; its delivery or report may still say so.
	if start, tip, err := s.git.Start(ctx, c.Path); err == nil {
		it.Landed = history.Landed(start, tip, it.Ahead)
	}
	return board.WithAgent(it, s.now(), agentID), nil
}

// checkoutGit is what git says about a checkout against its base branch.
type checkoutGit struct {
	commits []history.Commit
	working history.Changes
	files   []board.ChangedFile
}

// gitOf reads what git says about the checkout at dir, through the board
// cache when there is one.
func (s *Service) gitOf(ctx context.Context, dir, base string) (checkoutGit, error) {
	if s.boardReads == nil {
		return s.readGit(ctx, dir, base)
	}
	v, err := s.boardReads.Do(strings.Join([]string{dir, base}, "\x00"), func() (any, error) {
		return s.readGit(ctx, dir, base)
	})
	g, _ := v.(checkoutGit)
	return g, err
}

func (s *Service) readGit(ctx context.Context, dir, base string) (checkoutGit, error) {
	commits, err := s.git.Log(ctx, dir, base, history.MaxCommits)
	if err != nil {
		return checkoutGit{}, err
	}
	working, err := s.git.WorkingChanges(ctx, dir, history.MaxFiles)
	if err != nil {
		return checkoutGit{}, err
	}
	files, err := s.git.BranchFiles(ctx, dir, base, history.MaxFiles)
	if err != nil {
		return checkoutGit{}, err
	}
	return checkoutGit{commits: commits, working: working, files: files}, nil
}
