package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, h http.HandlerFunc) (*Client, *[]time.Duration) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(srv.URL, "wsm_test", "1.2.3")
	var slept []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	return c, &slept
}

func TestGetTagSuccess(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags/7" || r.Header.Get("Authorization") != "Bearer wsm_test" ||
			r.Header.Get("User-Agent") != "terraform-provider-uptimeify/1.2.3" {
			t.Errorf("unexpected request %s %v", r.URL.Path, r.Header)
		}
		_, _ = w.Write([]byte(`{"id":7,"publicId":"p","customerId":null,"name":"prod","color":"blue","createdAt":"a","updatedAt":"b"}`))
	})
	tag, err := c.GetTag(context.Background(), "7")
	if err != nil || tag.ID != 7 || tag.Name != "prod" || tag.CustomerID != nil {
		t.Fatalf("got %+v, %v", tag, err)
	}
}

func TestErrorFormAndNotFound(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"statusCode":404,"statusMessage":"Tag not found","data":{"code":"tagNotFound","requestId":"req-1"}}`))
	})
	_, err := c.GetTag(context.Background(), "9")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Code != "tagNotFound" || apiErr.RequestID != "req-1" || apiErr.StatusMessage != "Tag not found" {
		t.Fatalf("got %#v", err)
	}
	if !IsNotFound(err) {
		t.Fatal("IsNotFound = false")
	}
}

// A 400 invalidRequestBody names the fields in data.issues; the diagnostic must show them,
// otherwise the user only reads "Invalid request body" and has to guess which attribute is wrong.
func TestValidationIssuesInError(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"statusCode":400,"statusMessage":"Invalid request body","data":{"code":"invalidRequestBody",` +
			`"issues":[{"path":"config.port","message":"Expected number"},{"path":"","message":"Unrecognized key"}],"requestId":"req-2"}}`))
	})
	_, err := c.GetTag(context.Background(), "1")
	apiErr, ok := err.(*APIError)
	if !ok || len(apiErr.Issues) != 2 || apiErr.Issues[0].Path != "config.port" {
		t.Fatalf("got %#v", err)
	}
	want := "uptimeify API: HTTP 400 Invalid request body (code invalidRequestBody) [requestId req-2]\n  - config.port: Expected number\n  - Unrecognized key"
	if err.Error() != want {
		t.Fatalf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestRetry429ThenSuccess(t *testing.T) {
	calls := 0
	c, slept := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "x" {
			t.Errorf("body not resent on retry: %v", body)
		}
		if calls == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"id":1,"name":"x","color":"red"}`))
	})
	if _, err := c.CreateTag(context.Background(), TagCreate{Name: "x", Color: "red"}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(*slept) != 1 || (*slept)[0] != 2*time.Second {
		t.Fatalf("calls=%d slept=%v", calls, *slept)
	}
}

func TestRetryIsBounded(t *testing.T) {
	calls := 0
	c, slept := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, err := c.GetTag(context.Background(), "1")
	if apiErr, ok := err.(*APIError); !ok || apiErr.StatusCode != 429 {
		t.Fatalf("got %v", err)
	}
	if calls != maxRetries+1 || (*slept)[0] != maxRetryAfter {
		t.Fatalf("calls=%d slept=%v", calls, *slept)
	}
}

// A running website create of the same customer is waited out for up to creationRetryBudget.
func TestRetryWebsiteCreationInProgress(t *testing.T) {
	calls := 0
	c, slept := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"statusCode":429,"data":{"code":"websiteCreationInProgress"}}`))
	})
	_, err := c.CreateTag(context.Background(), TagCreate{Name: "x"})
	if apiErr, ok := err.(*APIError); !ok || apiErr.Code != "websiteCreationInProgress" {
		t.Fatalf("got %v", err)
	}
	var total time.Duration
	for _, d := range *slept {
		if d < 0 || d > 6*time.Second {
			t.Fatalf("delay %v outside Retry-After + 1s jitter", d)
		}
		total += d
	}
	if total != creationRetryBudget || calls < 10 || calls != len(*slept)+1 {
		t.Fatalf("calls=%d total=%v slept=%v", calls, total, *slept)
	}
}

func TestNoRetryOf503ForPost(t *testing.T) {
	calls := 0
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	if _, err := c.CreateTag(context.Background(), TagCreate{Name: "x"}); err == nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	calls = 0
	_, _ = c.GetTag(context.Background(), "1")
	if calls != maxRetries+1 {
		t.Fatalf("GET 503 calls=%d", calls)
	}
}

// The list lookups use the envelope form ({ items, ... }).
func TestListsUseEnvelope(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/api/users?envelope=items":
			_, _ = w.Write([]byte(`{"items":[{"id":"u1","email":"a@example.test","name":null,"role":"admin","isActive":true,"language":"da"}],"total":1,"page":1,"perPage":1}`))
		case "/api/customers?envelope=items&fields=minimal":
			_, _ = w.Write([]byte(`{"items":[{"id":3,"publicId":"c-3","name":"Acme","status":"active"}],"total":1,"page":1,"perPage":0}`))
		default:
			t.Errorf("unexpected request %s", r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	})
	users, err := c.ListUsers(context.Background())
	if err != nil || len(users) != 1 || users[0].Language == nil || *users[0].Language != "da" {
		t.Fatalf("users %+v, %v", users, err)
	}
	customers, err := c.ListCustomers(context.Background())
	if err != nil || len(customers) != 1 || customers[0].ID != 3 {
		t.Fatalf("customers %+v, %v", customers, err)
	}
}

func TestListIMChatWorkspaces(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/api/im/chat/workspaces" {
			t.Errorf("unexpected request %s", r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"items":[{"id":4,"platform":"slack","name":null,"externalTeamId":"T1","createdAt":"a"}],"total":1,"page":1,"perPage":1,"slackAvailable":true}`))
	})
	ws, err := c.ListIMChatWorkspaces(context.Background())
	if err != nil || len(ws) != 1 || ws[0].ID != 4 || ws[0].ExternalTeamID != "T1" || ws[0].Name != nil {
		t.Fatalf("got %+v, %v", ws, err)
	}
}

// The consent raises the customer's bill: off by default, sent only where the API takes it.
func TestPaidQuotaConsent(t *testing.T) {
	var got map[string]any
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{}`))
	})
	for _, tc := range []struct {
		method, path string
		consent      bool
		want         bool
	}{
		{"POST", "/api/websites", false, false},
		{"POST", "/api/websites", true, true},
		{"PATCH", "/api/websites/7", true, true},
		{"POST", "/api/dns-monitors", true, true},
		{"PATCH", "/api/imap-pop-monitors/7", true, true},
		{"POST", "/api/third-party-monitors", true, true},
		{"POST", "/api/customers/7/domains", true, true},
		{"PATCH", "/api/customer-domains/7", true, true},
		{"PATCH", "/api/customers/7", true, true},
		{"POST", "/api/customers", true, false},
		{"POST", "/api/customers/7/ips", true, false},
		{"POST", "/api/websites/7/heartbeat-token/rotate", true, false},
		{"POST", "/api/tags", true, false},
		{"PUT", "/api/websites/7", true, false},
	} {
		c.AllowPaidQuotaUpgrade = tc.consent
		in := map[string]any{"name": "x"}
		if err := c.Do(context.Background(), tc.method, tc.path, in, nil); err != nil {
			t.Fatal(err)
		}
		if v, sent := got["allowPaidQuotaUpgrade"]; sent != tc.want || (sent && v != true) || got["name"] != "x" {
			t.Errorf("%s %s consent=%v: sent %v", tc.method, tc.path, tc.consent, got)
		}
		if len(in) != 1 {
			t.Errorf("caller's body changed: %v", in)
		}
	}
}

func TestPaidQuotaError(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"statusCode":403,"statusMessage":"Monitor quota reached at 50 monitors.","data":{"code":"paidQuotaUpgradeNotAuthorized"}}`))
	})
	_, err := c.CreateMonitor(context.Background(), "dns-monitors", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "allow_paid_quota_upgrade = true") || !strings.Contains(err.Error(), "50 monitors") {
		t.Fatalf("got %v", err)
	}
}

func TestSecretForNewHostError(t *testing.T) {
	for _, code := range []string{"monitorSecretRequiredForNewTarget", "smtpPasswordRequiredForNewHost", "channelSecretRequiredForNewTarget"} {
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"statusCode":400,"statusMessage":"send it again","data":{"code":"` + code + `"}}`))
		})
		_, err := c.UpdateSMTP(context.Background(), map[string]any{"host": "mail.example.com"})
		if err == nil || !strings.Contains(err.Error(), "_wo_version") || !strings.Contains(err.Error(), "send it again") {
			t.Errorf("%s: got %v", code, err)
		}
	}
}

func TestListCveProductsPagesAndFilters(t *testing.T) {
	var pages []string
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		pages = append(pages, q.Get("page"))
		if r.URL.Path != "/api/cve-products" || q.Get("search") != "php" || q.Get("category") != "" || q.Get("perPage") != "200" {
			t.Errorf("unexpected request %s", r.URL.String())
		}
		item := `{"slug":"p` + q.Get("page") + `","name":"P","vendor":null,"category":"runtime","source":"nvd","branches":[{"key":"8.4","label":"8.4"}],"supportsVersion":true}`
		_, _ = w.Write([]byte(`{"items":[` + item + `],"total":2,"page":1,"perPage":200}`))
	})
	got, err := c.ListCveProducts(context.Background(), "php", "")
	if err != nil || len(got) != 2 || got[1].Slug != "p2" || got[0].Vendor != nil || got[0].Branches[0].Key != "8.4" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if strings.Join(pages, ",") != "1,2" {
		t.Errorf("pages %v", pages)
	}
}

func TestCveMonitorPatchSendsOnlyKeys(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Method != http.MethodPatch || r.URL.Path != "/api/cve-monitors/7" || len(body) != 1 || body["name"] != "x" {
			t.Errorf("unexpected %s %s %v", r.Method, r.URL.Path, body)
		}
		_, _ = w.Write([]byte(`{"id":7,"name":"x","immediateMinSeverity":null,"products":[]}`))
	})
	m, err := c.UpdateCveMonitor(context.Background(), "7", map[string]any{"name": "x"})
	if err != nil || m.Name != "x" || m.ImmediateMinSeverity != nil {
		t.Fatalf("got %+v, %v", m, err)
	}
}
