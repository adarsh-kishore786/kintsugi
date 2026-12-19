package orchestrate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

// dispatchClient is the small OpenAI-compatible client used by the loop's
// heal/attack dispatch layer. It deliberately lives in tools/ because
// the CLI spec allows LLM calls only from loop/patch dispatch.
type dispatchClient struct {
	baseURL string
	apiKey  string
	http    *http.Client

	maxAttempts int
	retryBase   time.Duration
}

type dispatchMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type dispatchRequest struct {
	Model       string            `json:"model"`
	Messages    []dispatchMessage `json:"messages"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	Temperature *float64          `json:"temperature,omitempty"`
}

type dispatchResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content          *string `json:"content"`
			ReasoningContent string  `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		Cost             float64 `json:"cost"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type dispatchHTTPError struct {
	status int
	body   string
}

func (e *dispatchHTTPError) Error() string {
	return fmt.Sprintf("nexus: HTTP %d: %s", e.status, e.body)
}

// newDispatchClient resolves the Nexus endpoint/key from the environment.
// Returning nil means no endpoint/credentials are configured; the loop
// then falls back to the deterministic proposal/patch queues on disk.
// (The CLI intentionally does not read the developer's OpenCode config,
// so deterministic loop tests never make unintended network calls.)
func newDispatchClient() *dispatchClient {
	key := resolveDispatchKey()
	base := strings.TrimRight(os.Getenv("NEXUS_BASE_URL"), "/")
	if base == "" {
		if key == "" {
			return nil
		}
		base = "https://api.fireworks.ai/inference/v1"
	}
	// A custom base URL (for example a local fake server in tests) is
	// enough to enable dispatch even when no key is configured.
	if key == "" && os.Getenv("NEXUS_BASE_URL") == "" {
		return nil
	}
	return &dispatchClient{
		baseURL:     base,
		apiKey:      key,
		http:        &http.Client{Timeout: 10 * time.Minute},
		maxAttempts: 3,
		retryBase:   2 * time.Second,
	}
}

func resolveDispatchKey() string {
	for _, env := range []string{"FIREWORKS_API_KEY", "NEXUS_API_KEY"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	return ""
}

func (c *dispatchClient) chat(ctx context.Context, system, user string, maxTokens int) (string, error) {
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	req := dispatchRequest{
		Model: "auto",
		Messages: []dispatchMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		MaxTokens: maxTokens,
	}
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	var lastErr error
	attempts := c.maxAttempts
	if attempts <= 0 {
		attempts = 1
	}
	backoff := c.retryBase
	if backoff <= 0 {
		backoff = time.Second
	}
	for attempt := 1; attempt <= attempts; attempt++ {
		text, err := c.chatOnce(ctx, body)
		if err == nil {
			return text, nil
		}
		lastErr = err
		if !dispatchRetryable(err) || attempt == attempts {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return "", fmt.Errorf("dispatch: %w", lastErr)
}

func (c *dispatchClient) chatOnce(ctx context.Context, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", &dispatchHTTPError{status: resp.StatusCode, body: truncate(string(raw), 500)}
	}
	var parsed dispatchResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("nexus: decode: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("nexus: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("nexus: no choices in response")
	}
	msg := parsed.Choices[0].Message
	content := ""
	if msg.Content != nil {
		content = *msg.Content
	}
	if strings.TrimSpace(content) == "" {
		if msg.ReasoningContent != "" {
			content = msg.ReasoningContent
		} else {
			return "", fmt.Errorf("nexus: empty content (finish_reason=%s)", parsed.Choices[0].FinishReason)
		}
	}
	return content, nil
}

func dispatchRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var he *dispatchHTTPError
	if errors.As(err, &he) {
		return he.status == http.StatusTooManyRequests || he.status >= 500
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, frag := range []string{"timeout", "connection reset", "connection refused", "unexpected eof", "broken pipe"} {
		if strings.Contains(msg, frag) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------
// Store / prompt helpers
// ---------------------------------------------------------------------

func dispatchStoreFiles(root string) (map[string]string, error) {
	storeDir := filepath.Join(root, "store")
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(storeDir, e.Name()))
		if err != nil {
			return nil, err
		}
		files["store/"+e.Name()] = string(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(storeDir, "contract.md")); err == nil {
		files["store/contract.md"] = string(raw)
	}
	return files, nil
}

func renderDispatchStoreFiles(files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "### %s\n```\n%s\n```\n\n", name, strings.TrimRight(files[name], "\n"))
	}
	return b.String()
}

const dispatchHealSystemPrompt = `You are the heal agent for a 3-node replicated key-value store in Go inside a deterministic fault simulator.

Rules:
- You may ONLY edit files under store/.
- The client API signatures (Put/Get/Delete) and existing store.Event / store.Effect field names are frozen contracts. You may add fields, methods and files under store/, but do not rename or remove existing ones.
- The simulator owns physical facts (message delivery, faults, timing); the store owns every decision. Emit effects through Cluster.Step (see store/contract.md).
- Reply with edit blocks ONLY (no prose):

FILE: store/<name>.go
<<<<<<< SEARCH
<exact old lines copied from the file>
=======
<replacement lines>
>>>>>>> REPLACE

or, for a whole-file rewrite:

FILE: store/<name>.go
<<<<<<< FULL
<complete new file content>
>>>>>>> END`

func dispatchHealUserPrompt(root string, failures []ScheduleOutcome, cluster FailureCluster) (string, error) {
	files, err := dispatchStoreFiles(root)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# FAILURES TO FIX\n\n")
	if len(cluster.Schedules) > 0 {
		fmt.Fprintf(&b, "Failure cluster invariant=%s prefix_shape=%s schedules=%s\n\n",
			cluster.Invariant, cluster.PrefixShape, strings.Join(cluster.Schedules, ","))
	}
	for _, f := range failures {
		inv := f.Invariant
		if inv == "" {
			inv = "unknown"
		}
		fmt.Fprintf(&b, "### schedule=%s invariant=%s op=%d trace_line=%d\n", f.Schedule, inv, f.Op, f.TraceLine)
		if f.Detail != "" {
			fmt.Fprintf(&b, "verdict detail: %s\n", f.Detail)
		}
		if f.PrefixShape != "" {
			fmt.Fprintf(&b, "failing trace prefix shape: %s\n", f.PrefixShape)
		}
		b.WriteString("\n")
	}
	b.WriteString("# CURRENT STORE CODE\n\n")
	b.WriteString(renderDispatchStoreFiles(files))
	b.WriteString("\n# TASK\n")
	b.WriteString("Fix the failures above without breaking any previously passing schedule. Keep the change minimal and correct; emit the proper effects from Cluster.Step. Reply with edit blocks only.")
	return b.String(), nil
}

const dispatchAttackSystemPrompt = `You are an adversarial distributed-systems researcher attacking a 3-node replicated key-value store in Go inside a deterministic fault simulator.

You propose ONE new fault schedule that makes the current store violate one of the invariants or the liveness floor. State the mechanism in the code first, then the schedule.

Return ONLY a JSON object, no prose and no markdown fences:
{"hypothesis": "<mechanism in the current store code that should fail>", "targeted_invariant": "<invariant slug>", "schedule": {"seed": <int>, "nodes": 3, "events": [...]}}`

func dispatchAttackUserPrompt(root string, gen, attempt int, mode string) (string, error) {
	files, err := dispatchStoreFiles(root)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("## INVARIANTS\n")
	for _, inv := range []string{
		"liveness-floor", "no-lost-acknowledged-write", "monotonic-reads",
		"coordination-uniqueness", "history-prefix-agreement", "durable-write-survive-restart",
	} {
		fmt.Fprintf(&b, "- %s\n", inv)
	}
	b.WriteString("\n## CURRENT STORE CODE\n")
	b.WriteString(renderDispatchStoreFiles(files))
	b.WriteString("\n## SCHEDULE FORMAT\n")
	b.WriteString(`A schedule is JSON: {"seed": <int>, "nodes": 3, "events": [ ... ]}.
Each event has "at" (integer tick) and either "op" or "fault":
- op:    {"at": <tick>, "op": {"id": <unique int>, "client": <session int>, "kind": "put"|"get"|"delete", "key": "<string>", "value": "<string>", "to": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "crash", "node": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "restart", "node": <node 0..2>}}
- fault: {"at": <tick>, "fault": {"kind": "partition", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "heal", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "delay", "a": <node>, "b": <node>, "ticks": <int>}}
- fault: {"at": <tick>, "fault": {"kind": "drop", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "duplicate", "a": <node>, "b": <node>}}
- fault: {"at": <tick>, "fault": {"kind": "reorder", "a": <node>, "b": <node>}}

Constraints: nodes = 3; 1..200 events; ticks 0..10000; op ids unique and > 0; keys <= 64 chars; values <= 256 chars.
Validator rules: crash only a running node, restart only a crashed node, heal only a partitioned link.
The schedule must contain at least one fault-free window of length >= 10 ticks with a put (or delete) of a key followed by a LATER get of the SAME key.
`)
	b.WriteString("\n## EXISTING SUITE\n")
	if entries, err := os.ReadDir(filepath.Join(root, "suites", "train")); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, "suites", "train", e.Name()))
			if err != nil {
				continue
			}
			fmt.Fprintf(&b, "### %s\n%s\n", e.Name(), strings.TrimSpace(string(raw)))
		}
	} else if entries, err := os.ReadDir(filepath.Join(root, "agents", "suite", "train")); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, "agents", "suite", "train", e.Name()))
			if err != nil {
				continue
			}
			fmt.Fprintf(&b, "### %s\n%s\n", e.Name(), strings.TrimSpace(string(raw)))
		}
	}
	fmt.Fprintf(&b, "\n## TASK\nGeneration %d. Attempt %d. Mode: %s. Propose a schedule that the existing suite misses and that breaks the current store. Return ONLY the JSON object.\n", gen, attempt, mode)
	return b.String(), nil
}

// ---------------------------------------------------------------------
// Heal dispatch
// ---------------------------------------------------------------------

// dispatchHealCandidates asks the model for one candidate patch per
// failure cluster (bounded concurrency), validates the patch text, and
// writes each candidate to proposals/patches/<hash>.diff. It returns the
// generated diff paths in deterministic cluster order.
func dispatchHealCandidates(ctx context.Context, root string, client *dispatchClient, failures []ScheduleOutcome, clusters []FailureCluster, concurrency int) ([]string, error) {
	if client == nil || len(clusters) == 0 {
		return nil, nil
	}
	if concurrency <= 0 {
		concurrency = 1
	}
	if concurrency > len(clusters) {
		concurrency = len(clusters)
	}
	paths := make([]string, len(clusters))
	errs := make([]error, len(clusters))
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	for i, cluster := range clusters {
		wg.Add(1)
		go func(i int, cluster FailureCluster) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			paths[i], errs[i] = dispatchOneHeal(ctx, root, client, failures, cluster)
		}(i, cluster)
	}
	wg.Wait()
	var out []string
	for i, err := range errs {
		if err != nil {
			return nil, err
		}
		if paths[i] != "" {
			out = append(out, paths[i])
		}
	}
	return out, nil
}

func dispatchOneHeal(ctx context.Context, root string, client *dispatchClient, failures []ScheduleOutcome, cluster FailureCluster) (string, error) {
	user, err := dispatchHealUserPrompt(root, failures, cluster)
	if err != nil {
		return "", err
	}
	text, err := client.chat(ctx, dispatchHealSystemPrompt, user, 8192)
	if err != nil {
		return "", err
	}
	p, perr := parsePatch(text)
	if perr != nil {
		retryUser := user + "\n\nYour previous reply could not be parsed as a store/ patch: " + perr.Error() + "\nReply with edit blocks only."
		text, err = client.chat(ctx, dispatchHealSystemPrompt, retryUser, 8192)
		if err != nil {
			return "", err
		}
		p, perr = parsePatch(text)
		if perr != nil {
			return "", nil
		}
	}
	dir := filepath.Join(root, "proposals", "patches")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "heal-"+p.hash+".diff")
	if err := writeDispatchFileIfAbsent(path, []byte(text)); err != nil {
		return "", err
	}
	return path, nil
}

func writeDispatchFileIfAbsent(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// ---------------------------------------------------------------------
// Attack dispatch
// ---------------------------------------------------------------------

type dispatchedAttackProposal struct {
	Hypothesis        string          `json:"hypothesis"`
	TargetedInvariant string          `json:"targeted_invariant"`
	AttemptID         string          `json:"attempt_id"`
	Mode              string          `json:"mode"`
	Schedule          json.RawMessage `json:"schedule"`
}

// dispatchAttackProposals asks the model for attack proposals in
// round-robin modes and writes valid ones into proposals/ for the
// admission door. Invalid model output gets one self-repair round.
func dispatchAttackProposals(ctx context.Context, root string, client *dispatchClient, gen, attempts int) ([]string, error) {
	if client == nil || attempts <= 0 {
		return nil, nil
	}
	modes := []string{"hypothesis", "mutation", "swarm"}
	var out []string
	for i := 0; i < attempts; i++ {
		mode := modes[i%len(modes)]
		path, err := dispatchOneAttack(ctx, root, client, gen, i+1, mode)
		if err != nil {
			return nil, err
		}
		if path != "" {
			out = append(out, path)
		}
	}
	return out, nil
}

func dispatchOneAttack(ctx context.Context, root string, client *dispatchClient, gen, attempt int, mode string) (string, error) {
	user, err := dispatchAttackUserPrompt(root, gen, attempt, mode)
	if err != nil {
		return "", err
	}
	text, err := client.chat(ctx, dispatchAttackSystemPrompt, user, 8192)
	if err != nil {
		return "", err
	}
	s, prop, perr := parseAndValidateAttackText(text)
	if perr != nil {
		retryUser := user + "\n\nYour previous reply was rejected by the validator: " + perr.Error() + "\nReturn ONLY a corrected JSON object with the same shape."
		text, err = client.chat(ctx, dispatchAttackSystemPrompt, retryUser, 8192)
		if err != nil {
			return "", err
		}
		s, prop, perr = parseAndValidateAttackText(text)
		if perr != nil {
			return "", nil
		}
	}
	hash, err := attack.ContentHash(s)
	if err != nil {
		return "", err
	}
	short := hash
	if len(short) > 8 {
		short = short[:8]
	}
	rawSchedule, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	envelope := dispatchedAttackProposal{
		Hypothesis:        prop.Hypothesis,
		TargetedInvariant: prop.TargetedInvariant,
		AttemptID:         fmt.Sprintf("attack-g%d-%d", gen, attempt),
		Mode:              mode,
		Schedule:          rawSchedule,
	}
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	dir := filepath.Join(root, "proposals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("attack-g%03d-%03d-%s.json", gen, attempt, short))
	if err := writeDispatchFileIfAbsent(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func parseAndValidateAttackText(text string) (sim.Schedule, dispatchedAttackProposal, error) {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	start := strings.Index(normalized, "{")
	end := strings.LastIndex(normalized, "}")
	if start < 0 || end <= start {
		return sim.Schedule{}, dispatchedAttackProposal{}, fmt.Errorf("no JSON object in response")
	}
	var prop dispatchedAttackProposal
	if err := json.Unmarshal([]byte(normalized[start:end+1]), &prop); err != nil {
		return sim.Schedule{}, prop, fmt.Errorf("proposal JSON: %w", err)
	}
	if len(bytes.TrimSpace(prop.Schedule)) == 0 {
		return sim.Schedule{}, prop, fmt.Errorf("proposal has no schedule")
	}
	s, err := sim.ParseSchedule(prop.Schedule)
	if err != nil {
		return sim.Schedule{}, prop, err
	}
	decision := attack.ValidateWithOptions(s, attack.ValidateOptions{})
	if !decision.Valid {
		var parts []string
		for _, issue := range decision.Issues {
			parts = append(parts, issue.Code+": "+issue.Detail)
		}
		if len(parts) == 0 {
			parts = decision.Codes
		}
		return sim.Schedule{}, prop, fmt.Errorf("%s", strings.Join(parts, "; "))
	}
	return s, prop, nil
}
