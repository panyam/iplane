package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	provisionerv1 "github.com/inference-book/inference-plane/gen/go/provisioner/v1"
)

// An OpenAI client such as chakra sends fields iplane has no type for. vLLM
// reads them: seed makes a sample repeatable, chat_template_kwargs turns
// Qwen3's thinking off, structured_outputs constrains the reply, and
// logprobs asks for the tokens' log probabilities. The router reads only
// model, so every other field must reach the engine as sent, and the
// engine's reply must come back as sent, logprobs included.
const passthroughRequest = `{"model":"m/hosted","messages":[{"role":"system","content":"Answer."},{"role":"user","content":"2+2?"}],` +
	`"max_tokens":512,"seed":7,"logprobs":true,"top_logprobs":2,` +
	`"chat_template_kwargs":{"enable_thinking":false},` +
	`"structured_outputs":{"regex":"Answer: \\d+"},` +
	`"tools":[{"type":"function","function":{"name":"calc","parameters":{"type":"object"}}}],"tool_choice":"auto"}`

const passthroughReply = `{"id":"chatcmpl-lp","object":"chat.completion","model":"m/hosted",` +
	`"choices":[{"index":0,"message":{"role":"assistant","content":"Answer: 4"},` +
	`"logprobs":{"content":[{"token":"Answer","logprob":-0.01,"top_logprobs":[{"token":"Answer","logprob":-0.01},{"token":"The","logprob":-4.6}]}]},` +
	`"finish_reason":"stop"}],"usage":{"prompt_tokens":20,"completion_tokens":4,"total_tokens":24}}`

const passthroughStream = "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Answer\"},\"logprobs\":{\"content\":[{\"token\":\"Answer\",\"logprob\":-0.01,\"top_logprobs\":[]}]}}]}\n\n" +
	"data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":1,\"total_tokens\":21}}\n\n" +
	"data: [DONE]\n\n"

// echoEngine records the body it got and answers with reply.
type echoEngine struct {
	*httptest.Server
	mu   sync.Mutex
	body string
}

func newEchoEngine(t *testing.T, contentType, reply string) *echoEngine {
	t.Helper()
	e := &echoEngine{}
	e.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		e.body = string(b)
		e.mu.Unlock()
		w.Header().Set("Content-Type", contentType)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(e.Close)
	return e
}

func (e *echoEngine) got() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.body
}

// The routes a request can take to the engine: by model name, by deployment
// ID, and by model name through the scheduler's queue.
var passthroughRoutes = []string{"flat", "deploy-id", "flat-queued"}

// sendThrough posts body on route and returns the reply's body.
func sendThrough(t *testing.T, e *echoEngine, route, body string) string {
	t.Helper()
	dep := &provisionerv1.Deployment{
		Id:             "hosted",
		Model:          "m/hosted",
		State:          provisionerv1.DeploymentState_DEPLOYMENT_STATE_RUNNING,
		EngineEndpoint: e.URL,
	}
	list := func(*provisionerv1.ListDeploymentsRequest) (*provisionerv1.ListDeploymentsResponse, error) {
		return &provisionerv1.ListDeploymentsResponse{Deployments: []*provisionerv1.Deployment{dep}}, nil
	}
	path := "/v1/chat/completions"
	var r *Router
	switch route {
	case "flat":
		r = newFlatTestRouter(list)
	case "deploy-id":
		r = newTestRouter(func(*provisionerv1.DescribeDeploymentRequest) (*provisionerv1.DescribeDeploymentResponse, error) {
			return &provisionerv1.DescribeDeploymentResponse{Deployment: dep}, nil
		})
		path = "/v1/" + dep.GetId() + path
	case "flat-queued":
		r = New(&flatFakeClient{fakeDeploymentClient: &fakeDeploymentClient{}, list: list}, nil, WithQueue(2, 8))
		ctx, cancel := context.WithCancel(context.Background())
		r.Start(ctx)
		t.Cleanup(func() { r.Shutdown(); cancel() })
	}
	srv := httptest.NewServer(serveThroughMux(r))
	t.Cleanup(srv.Close)
	resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s: status %d, body %s", path, resp.StatusCode, b)
	}
	return string(b)
}

func TestFieldsTheRouterDoesNotKnowReachTheEngine(t *testing.T) {
	for _, route := range passthroughRoutes {
		t.Run(route, func(t *testing.T) {
			e := newEchoEngine(t, "application/json", passthroughReply)
			got := sendThrough(t, e, route, passthroughRequest)
			if e.got() != passthroughRequest {
				t.Errorf("the engine got\n%s\nwant the request as sent\n%s", e.got(), passthroughRequest)
			}
			if got != passthroughReply {
				t.Errorf("the client got\n%s\nwant the engine's reply, logprobs included\n%s", got, passthroughReply)
			}
		})
	}
}

func TestStreamedLogprobsComeBackAsSent(t *testing.T) {
	for _, route := range passthroughRoutes {
		t.Run(route, func(t *testing.T) {
			e := newEchoEngine(t, "text/event-stream", passthroughStream)
			req := strings.Replace(passthroughRequest, `"model":"m/hosted",`, `"model":"m/hosted","stream":true,"stream_options":{"include_usage":true},`, 1)
			got := sendThrough(t, e, route, req)
			if e.got() != req {
				t.Errorf("the engine got\n%s\nwant the request as sent\n%s", e.got(), req)
			}
			if got != passthroughStream {
				t.Errorf("the client got\n%q\nwant the engine's stream\n%q", got, passthroughStream)
			}
		})
	}
}
