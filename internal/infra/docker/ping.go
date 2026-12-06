package docker

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// Ping asks the engine at h for GET /_ping, the call the Docker CLI uses to
// check an engine is up. It speaks HTTP directly, so finding a host needs no
// Docker client library.
func Ping(ctx context.Context, h Host) error {
	u, err := url.Parse(h.Addr)
	if err != nil || u.Scheme == "" {
		return fmt.Errorf("not a Docker host address: %q", h.Addr)
	}

	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
	target := "http://docker/_ping"
	switch u.Scheme {
	case "unix":
		path := u.Path
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		}
	case "tcp":
		target = "http://" + u.Host + "/_ping"
		if h.TLS != nil {
			cfg, err := tlsConfig(*h.TLS)
			if err != nil {
				return err
			}
			tr.TLSClientConfig = cfg
			target = "https://" + u.Host + "/_ping"
		}
	default:
		return fmt.Errorf("scheme %q is not supported", u.Scheme)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		// The URL is made up for the socket; the dial error says more.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			return uerr.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ping answered status %d", resp.StatusCode)
	}
	return nil
}

// tlsConfig loads ca.pem, cert.pem and key.pem from t.Dir. Each file is
// optional, as with the Docker CLI.
func tlsConfig(t TLS) (*tls.Config, error) {
	// Without DOCKER_TLS_VERIFY the Docker CLI encrypts but does not check
	// the server's certificate; do the same.
	cfg := &tls.Config{InsecureSkipVerify: !t.Verify}
	ca, err := os.ReadFile(filepath.Join(t.Dir, "ca.pem"))
	switch {
	case err == nil:
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(ca) {
			return nil, fmt.Errorf("no certificates in %s", filepath.Join(t.Dir, "ca.pem"))
		}
		cfg.RootCAs = pool
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(t.Dir, "cert.pem"), filepath.Join(t.Dir, "key.pem"))
	switch {
	case err == nil:
		cfg.Certificates = []tls.Certificate{cert}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	return cfg, nil
}
