package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/glincker/git-incognito/internal/guard"
)

const (
	// ModernVersion is the stateless revision, served from per-request _meta.
	ModernVersion = "2026-07-28"

	metaVersionKey = "io.modelcontextprotocol/protocolVersion"

	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
	codeUnsupported    = -32022
)

// legacyVersions are the initialize-handshake revisions, newest first.
var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const instructions = "Private project notes. Use notes_search and notes_list to find notes, notes_read to open one. " +
	"Notes are never committed to the project repository."

type Config struct {
	Notes   *Notes
	Mode    Mode
	Backend Backend
	Version string
	Limits  Limits
	// Guard scans staged changes, or commits in a base..head range when rng is set.
	Guard func(rng string) (guard.Report, error)
	// Log receives short diagnostics. It must never be stdout.
	Log io.Writer
}

type Server struct {
	cfg         Config
	notes       *Notes
	mu          sync.Mutex
	out         io.Writer
	initialized bool
	served      int
}

func NewServer(cfg Config) *Server {
	if cfg.Mode == "" {
		cfg.Mode = ModeReadOnly
	}
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	if cfg.Limits.MaxMessageBytes == 0 {
		cfg.Limits = LimitsFromEnv(nil)
	}
	return &Server{cfg: cfg, notes: cfg.Notes}
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

func (s *Server) logf(format string, a ...any) {
	fmt.Fprintf(s.cfg.Log, "git-incognito mcp: "+format+"\n", a...)
}

// Serve reads newline delimited JSON-RPC from in until EOF, one message at a time.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	s.out = out
	r := bufio.NewReaderSize(in, 64*1024)
	for {
		line, tooLong, err := readLine(r, s.cfg.Limits.MaxMessageBytes)
		if len(bytes.TrimSpace(line)) > 0 || tooLong {
			if tooLong {
				s.send(nil, nil, &rpcError{Code: codeInvalidRequest, Message: "message too large"})
			} else {
				s.handleLine(line)
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// readLine returns one line, dropping the rest of it once it passes max bytes.
func readLine(r *bufio.Reader, max int) (line []byte, tooLong bool, err error) {
	for {
		part, isPrefix, e := r.ReadLine()
		if e != nil {
			return line, tooLong, e
		}
		if !tooLong {
			if len(line)+len(part) > max {
				tooLong = true
				line = nil
			} else {
				line = append(line, part...)
			}
		}
		if !isPrefix {
			return line, tooLong, nil
		}
	}
}

func (s *Server) handleLine(line []byte) {
	if !json.Valid(line) {
		s.send(nil, nil, &rpcError{Code: codeParse, Message: "parse error"})
		return
	}
	var req request
	if bytes.HasPrefix(bytes.TrimSpace(line), []byte("[")) || json.Unmarshal(line, &req) != nil {
		s.send(nil, nil, &rpcError{Code: codeInvalidRequest, Message: "invalid request: expected one JSON-RPC object per line"})
		return
	}
	if req.Method == "" {
		if len(req.Result) > 0 || len(req.Error) > 0 {
			return
		}
		s.send(req.ID, nil, &rpcError{Code: codeInvalidRequest, Message: "invalid request: method is required"})
		return
	}
	notification := len(req.ID) == 0
	if !notification && !validID(req.ID) {
		s.send(nil, nil, &rpcError{Code: codeInvalidRequest, Message: "invalid request: id must be a string or number"})
		return
	}
	if req.JSONRPC != "2.0" {
		if !notification {
			s.send(req.ID, nil, &rpcError{Code: codeInvalidRequest, Message: `invalid request: jsonrpc must be "2.0"`})
		}
		return
	}
	if notification {
		return
	}
	res, rerr := s.dispatch(req)
	s.send(req.ID, res, rerr)
}

func validID(id json.RawMessage) bool {
	t := bytes.TrimSpace(id)
	return len(t) > 0 && (t[0] == '"' || t[0] == '-' || (t[0] >= '0' && t[0] <= '9'))
}

func (s *Server) send(id json.RawMessage, result map[string]any, e *rpcError) {
	msg := map[string]any{"jsonrpc": "2.0"}
	if len(id) == 0 {
		msg["id"] = nil
	} else {
		msg["id"] = id
	}
	if e != nil {
		msg["error"] = e
	} else {
		msg["result"] = result
	}
	b, err := json.Marshal(msg)
	if err != nil {
		b = []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"internal error"}}`)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.out.Write(append(b, '\n'))
}

func allVersions() []string { return append([]string{ModernVersion}, legacyVersions...) }

func (s *Server) capabilities() map[string]any {
	return map[string]any{"tools": map[string]any{"listChanged": false}}
}

func (s *Server) serverInfo() map[string]any {
	v := s.cfg.Version
	if v == "" {
		v = "dev"
	}
	return map[string]any{"name": "git-incognito", "title": "git-incognito private notes", "version": v}
}

// requestedVersion extracts the per-request protocol version, if any.
func requestedVersion(params json.RawMessage) (string, bool) {
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if json.Unmarshal(params, &p) != nil {
		return "", false
	}
	raw, ok := p.Meta[metaVersionKey]
	if !ok {
		return "", false
	}
	var v string
	_ = json.Unmarshal(raw, &v)
	return v, true
}

func (s *Server) dispatch(req request) (map[string]any, *rpcError) {
	modern := false
	if v, ok := requestedVersion(req.Params); ok {
		if v != ModernVersion {
			return nil, &rpcError{Code: codeUnsupported, Message: "Unsupported protocol version",
				Data: map[string]any{"supported": allVersions(), "requested": v}}
		}
		modern = true
	}
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return map[string]any{}, nil
	case "server/discover":
		return map[string]any{"resultType": "complete", "supportedVersions": allVersions(), "capabilities": s.capabilities(),
			"_meta":        map[string]any{"io.modelcontextprotocol/serverInfo": s.serverInfo()},
			"instructions": instructions}, nil
	}
	if !modern && !s.initialized {
		return nil, &rpcError{Code: codeInvalidRequest, Message: "server not initialized: send initialize first"}
	}
	switch req.Method {
	case "tools/list":
		res := map[string]any{"tools": toolList(s.tools())}
		if modern {
			res["resultType"] = "complete"
		}
		return res, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil || p.Name == "" {
			return nil, &rpcError{Code: codeInvalidParams, Message: "invalid params: name is required"}
		}
		s.logf("tool %s", p.Name)
		res, rerr := s.callTool(p.Name, p.Arguments)
		if res != nil && modern {
			res["resultType"] = "complete"
		}
		return res, rerr
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "Method not found: " + req.Method}
}

func (s *Server) initialize(params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) == 0 || json.Unmarshal(params, &p) != nil || p.ProtocolVersion == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "invalid params: protocolVersion is required"}
	}
	// Echo a version we know, else offer our newest and let the client decide.
	version := legacyVersions[0]
	for _, v := range legacyVersions {
		if v == p.ProtocolVersion {
			version = v
		}
	}
	s.initialized = true
	return map[string]any{"protocolVersion": version, "capabilities": s.capabilities(), "serverInfo": s.serverInfo(), "instructions": instructions}, nil
}
