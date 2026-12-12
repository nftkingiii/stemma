// Package chain reads package source and deploy history from a gno.land
// node and its tx-indexer. Everything here is a read; nothing signs.
package chain

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nftkingiii/stemma/internal/fingerprint"
)

// Network names a chain's endpoints.
type Network struct {
	Name    string
	ChainID string
	RPC     string
	Indexer string
	Web     string
}

var Networks = map[string]Network{
	"onyx": {
		Name:    "onyx",
		ChainID: "onyx-1",
		RPC:     "https://rpc.onyx.testnets.gno.land",
		Indexer: "https://indexer.onyx.testnets.gno.land/graphql/query",
		Web:     "https://onyx.testnets.gno.land",
	},
	"mainnet": {
		Name:    "mainnet",
		ChainID: "gnoland-1",
		RPC:     "https://rpc.gno.land",
		Indexer: "https://indexer.gno.land/graphql/query",
		Web:     "https://gno.land",
	},
}

// Client queries one network. CacheDir, when set, stores file bodies:
// package source on gno.land never changes once deployed.
type Client struct {
	Net      Network
	CacheDir string
	HTTP     *http.Client
	// Interval is the minimum gap between requests across all goroutines.
	Interval time.Duration

	mu   sync.Mutex
	next time.Time // earliest time the next request may start
}

func New(net Network, cacheDir string) *Client {
	return &Client{Net: net, CacheDir: cacheDir, HTTP: &http.Client{Timeout: 30 * time.Second}, Interval: 400 * time.Millisecond}
}

// wait blocks until this client may send another request.
func (c *Client) wait() {
	c.mu.Lock()
	now := time.Now()
	start := c.next
	if start.Before(now) {
		start = now
	}
	c.next = start.Add(c.Interval)
	c.mu.Unlock()
	time.Sleep(time.Until(start))
}

// pause delays every request until d from now (a Retry-After answer).
func (c *Client) pause(d time.Duration) {
	c.mu.Lock()
	if t := time.Now().Add(d); t.After(c.next) {
		c.next = t
	}
	c.mu.Unlock()
}

// ErrNotFound is returned when a package or file does not exist.
var ErrNotFound = errors.New("not found")

// Query runs an abci_query and returns the decoded data.
func (c *Client) Query(path, data string) ([]byte, error) {
	u := fmt.Sprintf("%s/abci_query?path=%%22%s%%22&data=0x%s", c.Net.RPC, path, hex.EncodeToString([]byte(data)))
	var last error
	for attempt := 0; attempt < 9; attempt++ {
		if attempt > 0 {
			// Public RPCs rate-limit (HTTP 429): back off exponentially, up to 20 s.
			d := time.Duration(1<<attempt) * 300 * time.Millisecond
			if d > 20*time.Second {
				d = 20 * time.Second
			}
			time.Sleep(d)
		}
		c.wait()
		resp, err := c.HTTP.Get(u)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode == 429 {
			if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
				c.pause(time.Duration(secs) * time.Second)
			}
		}
		var out struct {
			Result struct {
				Response struct {
					ResponseBase struct {
						Error any    `json:"Error"`
						Data  string `json:"Data"`
						Log   string `json:"Log"`
					} `json:"ResponseBase"`
				} `json:"response"`
			} `json:"result"`
		}
		err = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			last = fmt.Errorf("rpc status %d", resp.StatusCode)
			continue
		}
		if err != nil {
			last = err
			continue
		}
		rb := out.Result.Response.ResponseBase
		if rb.Error != nil {
			msg := rb.Log
			if msg == "" {
				b, _ := json.Marshal(rb.Error)
				msg = string(b)
			}
			if strings.Contains(msg, "not") && (strings.Contains(msg, "found") || strings.Contains(msg, "exist")) {
				return nil, fmt.Errorf("%w: %s %s", ErrNotFound, path, data)
			}
			return nil, fmt.Errorf("query %s %s: %s", path, data, msg)
		}
		return base64.StdEncoding.DecodeString(rb.Data)
	}
	return nil, last
}

// Files returns every file of a package, in the order the node lists them.
func (c *Client) Files(pkg string) ([]fingerprint.File, error) {
	list, err := c.Query("vm/qfile", pkg)
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimSpace(string(list)), "\n")
	if len(names) == 0 || names[0] == "" {
		return nil, fmt.Errorf("%w: %s has no files", ErrNotFound, pkg)
	}
	files := make([]fingerprint.File, 0, len(names))
	for _, n := range names {
		body, err := c.file(pkg, n)
		if err != nil {
			return nil, err
		}
		files = append(files, fingerprint.File{Name: n, Body: body})
	}
	return files, nil
}

func (c *Client) file(pkg, name string) (string, error) {
	var cachePath string
	if c.CacheDir != "" {
		cachePath = filepath.Join(c.CacheDir, c.Net.Name, filepath.FromSlash(pkg), name)
		if b, err := os.ReadFile(cachePath); err == nil {
			return string(b), nil
		}
	}
	b, err := c.Query("vm/qfile", pkg+"/"+name)
	if err != nil {
		return "", err
	}
	if cachePath != "" {
		_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
		_ = os.WriteFile(cachePath, b, 0o644)
	}
	return string(b), nil
}

// Paths lists package paths under a prefix such as "gno.land/r/".
func (c *Client) Paths(prefix string) ([]string, error) {
	b, err := c.Query("vm/qpaths?limit=10000", prefix)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}

// Meta is what the node reports about a package.
type Meta struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Creator string `json:"creator"`
}

func (c *Client) Meta(pkg string) (Meta, error) {
	var m Meta
	b, err := c.Query("vm/qpkgmeta_json", pkg)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(b, &m)
	return m, err
}

// Deploy is a successful MsgAddPackage seen by the indexer.
type Deploy struct {
	Height  int64
	Creator string
}

// Deploys returns the first successful deploy of every package the
// indexer knows. Height 0 means genesis.
func (c *Client) Deploys() (map[string]Deploy, error) {
	if c.Net.Indexer == "" {
		return nil, errors.New("no indexer configured for " + c.Net.Name)
	}
	q := `{ transactions(filter: {success: true, message: {type_url: add_package}}) { block_height messages { value { ... on MsgAddPackage { creator package { path } } } } } }`
	body, _ := json.Marshal(map[string]string{"query": q})
	resp, err := c.HTTP.Post(c.Net.Indexer, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Data struct {
			Transactions []struct {
				BlockHeight int64 `json:"block_height"`
				Messages    []struct {
					Value struct {
						Creator string `json:"creator"`
						Package *struct {
							Path string `json:"path"`
						} `json:"package"`
					} `json:"value"`
				} `json:"messages"`
			} `json:"transactions"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, errors.New(out.Errors[0].Message)
	}
	m := map[string]Deploy{}
	for _, tx := range out.Data.Transactions {
		for _, msg := range tx.Messages {
			if msg.Value.Package == nil {
				continue
			}
			p := msg.Value.Package.Path
			if d, ok := m[p]; ok && d.Height <= tx.BlockHeight {
				continue
			}
			m[p] = Deploy{Height: tx.BlockHeight, Creator: msg.Value.Creator}
		}
	}
	return m, nil
}
