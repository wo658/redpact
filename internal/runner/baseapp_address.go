package runner

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// Redpact picks the ports base apps are reached at from this range. It is
// beside the runtime's own port and below Kubernetes NodePorts and the
// ephemeral ranges, so neither Docker nor an outgoing connection takes one.
const (
	firstAppPort = 23500
	appPorts     = 500
)

var errBaseAppsClosed = errors.New("the runtime is stopping")

// BaseAppPorts says which port of this machine a repository's base app is
// reached at; store.BaseAppPorts is one.
type BaseAppPorts interface {
	// Chosen is what the user set, by the path of a repository's main
	// worktree.
	Chosen() (map[string]int, error)
	// Saved is what Redpact picked earlier, by repository ID.
	Saved() (map[string]int, error)
	Save(repoID string, port int) error
}

// front is the address a base app is reached at. Every commit's container
// gets a port of its own, so two can run while they are swapped; front
// keeps one port open and passes its connections to the current one.
type front struct {
	ln   net.Listener
	port int

	mu     sync.Mutex
	target string
}

func newFront(ln net.Listener, port int) *front {
	f := &front{ln: ln, port: port}
	go f.serve()
	return f
}

// point sends new connections to target, a host and port.
func (f *front) point(target string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.target = target
}

// close lets go of the port. Open connections end with the app's container.
func (f *front) close() { _ = f.ln.Close() }

func (f *front) serve() {
	for {
		conn, err := f.ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// Such as too many open files, which passes.
			time.Sleep(50 * time.Millisecond)
			continue
		}
		f.mu.Lock()
		target := f.target
		f.mu.Unlock()
		go pass(conn, target)
	}
}

// pass joins client to target until both sides are done or one breaks. It
// copies bytes rather than speaking HTTP, so WebSockets and event streams
// work as they do without it.
func pass(client net.Conn, target string) {
	defer client.Close()
	if target == "" {
		return
	}
	app, err := net.DialTimeout("tcp", target, 5*time.Second)
	if err != nil {
		return
	}
	defer app.Close()
	// Each side says whether it came to its end rather than broke.
	done := make(chan bool, 2)
	join := func(dst, src net.Conn) {
		_, err := io.Copy(dst, src)
		if half, ok := dst.(interface{ CloseWrite() error }); ok && err == nil {
			err = half.CloseWrite()
		}
		done <- err == nil
	}
	go join(app, client)
	go join(client, app)
	if ended := <-done; ended {
		<-done
	}
}

// openFront opens the address of repo's app: the port the user chose, else
// the one it had before, else a free one, which it then keeps. s.mu is
// held.
func (s *BaseApps) openFront(repo, id string) (*front, error) {
	if s.closed {
		return nil, errBaseAppsClosed
	}
	listen := s.Listen
	if listen == nil {
		listen = listenLocal
	}
	chosen, err := s.Ports.Chosen()
	if err != nil {
		return nil, err
	}
	if port := chosen[repo]; port != 0 {
		ln, err := listen(port)
		if err != nil {
			return nil, fmt.Errorf("cannot open port %d, which config.json sets for this app: %w", port, err)
		}
		return newFront(ln, port), nil
	}
	saved, err := s.Ports.Saved()
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved app ports: %w", err)
	}
	taken := map[int]bool{}
	for _, port := range chosen {
		taken[port] = true
	}
	for other, port := range saved {
		if other != id {
			taken[port] = true
		}
	}
	for _, port := range candidatePorts(id, saved[id]) {
		if taken[port] {
			continue
		}
		ln, err := listen(port)
		if err != nil {
			continue
		}
		switch saved[id] {
		case port:
		case 0:
			if err := s.Ports.Save(id, port); err != nil {
				s.logf("cannot save port %d of the base app of %s: %v", port, repo, err)
			}
		default:
			// The saved port stays the app's: what holds it may be gone
			// the next time.
			s.logf("port %d of the base app of %s is in use; using %d for now", saved[id], repo, port)
		}
		return newFront(ln, port), nil
	}
	return nil, fmt.Errorf("no port from %d to %d is free for the app", firstAppPort, firstAppPort+appPorts-1)
}

// candidatePorts lists the ports to try for a repository, the saved one
// first. The rest start at a place its ID gives, so it mostly gets the same
// port even when none could be saved.
func candidatePorts(id string, saved int) []int {
	var ports []int
	if saved != 0 {
		ports = append(ports, saved)
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	start := int(h.Sum32() % appPorts)
	for i := range appPorts {
		ports = append(ports, firstAppPort+(start+i)%appPorts)
	}
	return ports
}

// Close lets go of the apps' addresses, so the next runtime can open them
// at once. The apps keep running for it to take over.
func (s *BaseApps) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for _, app := range s.apps {
		if app.front != nil {
			app.front.close()
			app.front = nil
		}
	}
}

func baseAppURL(port int) string { return "http://127.0.0.1:" + strconv.Itoa(port) }

// listenLocal opens port on 127.0.0.1. It asks first whether something
// answers there: macOS lets a listener on 127.0.0.1 open beside one on
// every address, and it would take that program's connections.
func listenLocal(port int) (net.Listener, error) {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		_ = conn.Close()
		return nil, fmt.Errorf("another program listens on %s", addr)
	}
	return net.Listen("tcp", addr)
}
