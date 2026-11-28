// paper is the Intel (darwin/amd64) stand-in for Paper Desktop's bundled CLI, which
// ships for Apple Silicon only. `paper mcp` relays MCP stdio traffic to the Streamable
// HTTP endpoint that Paper Desktop serves on localhost.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	desktopBaseURL  = "http://127.0.0.1:29979"
	mcpEndpoint     = desktopBaseURL + "/mcp"
	configEndpoint  = desktopBaseURL + "/mcp/desktop/config.json"
	remoteConfigURL = "https://app.paper.design/mcp/desktop/config.json"

	// Paper Desktop reads the caller's identity from this _meta key (or query parameter).
	clientInfoKey = "io.modelcontextprotocol/clientInfo"

	liveConfigTTL = 5 * time.Minute

	unavailableText = "Paper Desktop is not reachable on 127.0.0.1:29979. " +
		"Tell the user to open the Paper app, sign in and open a file, then try again."
	undiscoveredText = "You MUST tell the user that Paper MCP tools could not be discovered: " +
		"Paper Desktop is not running and the tool list could not be downloaded. " +
		"They should open the Paper app and restart this agent session."
)

// version is stamped by build.sh.
var version = "dev"

var supportedProtocols = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "2024-10-07"}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type mcpConfig struct {
	Tools        json.RawMessage `json:"tools"`
	Instructions string          `json:"instructions,omitempty"`
}

type relay struct {
	// One id for the life of the process: Paper Desktop creates sessions on demand, so
	// reusing it lets a restarted desktop app pick the conversation back up.
	sessionID string
	calls     *http.Client

	outMu sync.Mutex
	out   *bufio.Writer

	infoMu     sync.Mutex
	clientInfo json.RawMessage

	cfgMu   sync.Mutex
	cfg     *mcpConfig
	cfgLive bool
	cfgAt   time.Time
}

func main() {
	if len(os.Args) < 2 {
		usage(os.Stdout)
		return
	}

	switch os.Args[1] {
	case "mcp":
		runRelay()
	case "version", "--version", "-v":
		fmt.Println("paper " + version)
	case "help", "--help", "-h":
		usage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "paper: unknown command %q\n\n", os.Args[1])
		usage(os.Stderr)
		os.Exit(2)
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, "Paper CLI (Intel relay)\n\nUsage:\n  paper <command>\n\nCommands:\n"+
		"  mcp      Start the MCP stdio relay\n  version  Print the version\n")
}

func runRelay() {
	r := &relay{
		sessionID: newUUIDv4(),
		// No overall timeout: exports and screenshots can run long. Only connecting is bounded.
		calls: &http.Client{Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		}},
		out: bufio.NewWriter(os.Stdout),
	}

	var pending sync.WaitGroup
	in := bufio.NewReader(os.Stdin)

	for {
		line, err := in.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			pending.Add(1)
			go func(line []byte) {
				defer pending.Done()
				r.handleLine(line)
			}(line)
		}
		if err != nil {
			break
		}
	}

	pending.Wait()
	r.shutdown()
}

func (r *relay) handleLine(line []byte) {
	if line[0] != '[' {
		if resp := r.handle(line); resp != nil {
			r.write(resp)
		}
		return
	}

	var batch []json.RawMessage
	if err := json.Unmarshal(line, &batch); err != nil {
		r.write(rpcError(nil, -32700, "Parse error"))
		return
	}

	var responses []json.RawMessage
	for _, item := range batch {
		if resp := r.handle(item); resp != nil {
			responses = append(responses, resp)
		}
	}
	if len(responses) > 0 {
		data, _ := json.Marshal(responses)
		r.write(data)
	}
}

// handle answers one client message, returning nil when no response is owed.
func (r *relay) handle(raw json.RawMessage) json.RawMessage {
	var msg rpcMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return rpcError(nil, -32700, "Parse error")
	}
	if msg.Method == "" {
		return nil
	}

	if !hasID(msg.ID) {
		// Cancellation is the only notification the desktop server acts on.
		if msg.Method == "notifications/cancelled" {
			r.post(raw, nil)
		}
		return nil
	}

	switch msg.Method {
	case "initialize":
		return r.initialize(msg)
	case "ping":
		return rpcResult(msg.ID, struct{}{})
	case "tools/list":
		return rpcResult(msg.ID, map[string]any{"tools": r.config().Tools})
	case "tools/call":
		return r.callTool(msg)
	default:
		return rpcError(msg.ID, -32601, "Method not found: "+msg.Method)
	}
}

// initialize is answered locally so the agent can connect before Paper Desktop is open.
func (r *relay) initialize(msg rpcMessage) json.RawMessage {
	var params struct {
		ProtocolVersion string          `json:"protocolVersion"`
		ClientInfo      json.RawMessage `json:"clientInfo"`
	}
	json.Unmarshal(msg.Params, &params)

	if len(params.ClientInfo) > 0 {
		r.infoMu.Lock()
		r.clientInfo = params.ClientInfo
		r.infoMu.Unlock()
	}

	result := map[string]any{
		"protocolVersion": negotiateProtocol(params.ProtocolVersion),
		"capabilities":    map[string]any{"tools": struct{}{}},
		"serverInfo":      map[string]string{"name": "paper-desktop", "version": version},
	}
	if instructions := r.config().Instructions; instructions != "" {
		result["instructions"] = instructions
	}
	return rpcResult(msg.ID, result)
}

func (r *relay) callTool(msg rpcMessage) json.RawMessage {
	msg.Params = r.withClientInfo(msg.Params)
	body, _ := json.Marshal(msg)

	resp, err := r.post(body, msg.ID)
	if err != nil {
		return toolError(msg.ID, err.Error())
	}
	if resp == nil {
		return toolError(msg.ID, "Paper Desktop closed the request without a response.")
	}
	return resp
}

// post sends one message to Paper Desktop and returns the response matching id, if any.
// Other messages on the response stream (progress, logs) are passed through to the client.
func (r *relay) post(body []byte, id json.RawMessage) (json.RawMessage, error) {
	req, err := http.NewRequest(http.MethodPost, mcpEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Paper-From", "CLI")
	req.Header.Set("Mcp-Session-Id", r.sessionID)

	res, err := r.calls.Do(req)
	if err != nil {
		return nil, errors.New(unavailableText)
	}
	defer res.Body.Close()

	mediaType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" && res.StatusCode < 400 {
		return r.readEventStream(res.Body, id)
	}

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, errors.New(unavailableText)
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("Paper Desktop returned HTTP %d: %s", res.StatusCode, serverMessage(data))
	}
	return r.pickResponse(data, id), nil
}

func (r *relay) readEventStream(body io.Reader, id json.RawMessage) (json.RawMessage, error) {
	reader := bufio.NewReader(body)
	var data []string

	for {
		line, err := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")

		switch {
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case line == "" && len(data) > 0:
			event := []byte(strings.Join(data, "\n"))
			data = nil
			if resp := r.pickResponse(event, id); resp != nil {
				return resp, nil
			}
		}

		if err != nil {
			// Stream ended; a final event may lack its terminating blank line.
			return r.pickResponse([]byte(strings.Join(data, "\n")), id), nil
		}
	}
}

// pickResponse returns the response to id from a JSON-RPC payload and forwards the rest.
func (r *relay) pickResponse(payload []byte, id json.RawMessage) json.RawMessage {
	payload = bytes.TrimSpace(payload)
	if len(payload) == 0 {
		return nil
	}

	messages := []json.RawMessage{payload}
	if payload[0] == '[' {
		if err := json.Unmarshal(payload, &messages); err != nil {
			return nil
		}
	}

	var found json.RawMessage
	for _, message := range messages {
		var envelope rpcMessage
		if err := json.Unmarshal(message, &envelope); err != nil {
			continue
		}
		if envelope.Method == "" && hasID(id) && bytes.Equal(bytes.TrimSpace(envelope.ID), bytes.TrimSpace(id)) {
			found = message
			continue
		}
		if envelope.Method != "" {
			r.write(message)
		}
	}
	return found
}

// withClientInfo tags a request with the caller's identity. Paper Desktop never sees
// `initialize` from this relay, so this is how it learns which agent is connected.
func (r *relay) withClientInfo(params json.RawMessage) json.RawMessage {
	r.infoMu.Lock()
	info := r.clientInfo
	r.infoMu.Unlock()
	if len(info) == 0 {
		return params
	}

	fields := map[string]json.RawMessage{}
	if len(params) > 0 && json.Unmarshal(params, &fields) != nil {
		return params
	}
	meta := map[string]json.RawMessage{}
	if raw, ok := fields["_meta"]; ok && json.Unmarshal(raw, &meta) != nil {
		return params
	}

	meta[clientInfoKey] = info
	fields["_meta"], _ = json.Marshal(meta)
	tagged, err := json.Marshal(fields)
	if err != nil {
		return params
	}
	return tagged
}

// config resolves tool definitions and instructions: live from Paper Desktop when it is
// running, otherwise the published snapshot, so tools stay listed while the app is closed.
func (r *relay) config() mcpConfig {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()

	if r.cfg != nil && r.cfgLive && time.Since(r.cfgAt) < liveConfigTTL {
		return *r.cfg
	}

	// The desktop app waits up to 10s for its page to expose the MCP handlers.
	if cfg, err := r.fetchConfig(r.liveConfigURL(), 11*time.Second, true); err == nil {
		r.cfg, r.cfgLive, r.cfgAt = cfg, true, time.Now()
		return *cfg
	}

	if r.cfg != nil {
		return *r.cfg
	}

	if cfg, err := r.fetchConfig(remoteConfigURL, 6*time.Second, false); err == nil {
		r.cfg, r.cfgLive, r.cfgAt = cfg, false, time.Now()
		return *cfg
	}

	return mcpConfig{Tools: json.RawMessage("[]"), Instructions: undiscoveredText}
}

func (r *relay) liveConfigURL() string {
	r.infoMu.Lock()
	info := r.clientInfo
	r.infoMu.Unlock()
	if len(info) == 0 {
		return configEndpoint
	}
	return configEndpoint + "?" + url.Values{clientInfoKey: {string(info)}}.Encode()
}

func (r *relay) fetchConfig(target string, timeout time.Duration, fromCLI bool) (*mcpConfig, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if fromCLI {
		req.Header.Set("X-Paper-From", "CLI")
	}

	client := &http.Client{Timeout: timeout}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", res.StatusCode)
	}

	var cfg mcpConfig
	if err := json.NewDecoder(res.Body).Decode(&cfg); err != nil {
		return nil, err
	}
	if tools := bytes.TrimSpace(cfg.Tools); len(tools) == 0 || tools[0] != '[' {
		return nil, fmt.Errorf("config has no tool list")
	}
	return &cfg, nil
}

// shutdown tells Paper Desktop the agent is gone so it can release the session.
func (r *relay) shutdown() {
	req, err := http.NewRequest(http.MethodDelete, mcpEndpoint, nil)
	if err != nil {
		return
	}
	req.Header.Set("X-Paper-From", "CLI")
	req.Header.Set("Mcp-Session-Id", r.sessionID)

	client := &http.Client{Timeout: 2 * time.Second}
	if res, err := client.Do(req); err == nil {
		res.Body.Close()
	}
}

func (r *relay) write(message []byte) {
	r.outMu.Lock()
	defer r.outMu.Unlock()
	r.out.Write(bytes.TrimSpace(message))
	r.out.WriteByte('\n')
	r.out.Flush()
}

func negotiateProtocol(requested string) string {
	for _, v := range supportedProtocols {
		if v == requested {
			return v
		}
	}
	return supportedProtocols[0]
}

func hasID(id json.RawMessage) bool {
	id = bytes.TrimSpace(id)
	return len(id) > 0 && !bytes.Equal(id, []byte("null"))
}

func rpcResult(id json.RawMessage, result any) json.RawMessage {
	data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	return data
}

func rpcError(id json.RawMessage, code int, message string) json.RawMessage {
	if id == nil {
		id = json.RawMessage("null")
	}
	data, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   map[string]any{"code": code, "message": message},
	})
	return data
}

// toolError reports a failure as a tool result so the agent can read it and tell the user.
func toolError(id json.RawMessage, text string) json.RawMessage {
	return rpcResult(id, map[string]any{
		"content": []map[string]string{{"type": "text", "text": text}},
		"isError": true,
	})
}

// serverMessage pulls the human-readable part out of a Paper Desktop error body.
func serverMessage(body []byte) string {
	var fields map[string]any
	if json.Unmarshal(body, &fields) == nil {
		for _, key := range []string{"error_description", "message"} {
			if text, ok := fields[key].(string); ok && text != "" {
				return text
			}
		}
	}
	return strings.TrimSpace(string(body))
}

func newUUIDv4() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
