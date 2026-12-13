// Copyright 2026 Musubi Contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Author: sh0jitmy

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sh0jitmy/musubi/internal/common/notification"
	"github.com/sh0jitmy/musubi/internal/common/types"
	"github.com/sh0jitmy/musubi/internal/database"
	"github.com/sh0jitmy/musubi/internal/gateway"
	"github.com/sh0jitmy/musubi/internal/state"
	"github.com/sh0jitmy/musubi/internal/testutil/snmpmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type e2eEnv struct {
	agent      *snmpmock.MockAgent
	agentPort  int
	apiServer  *httptest.Server
	httpClient *http.Client
	backupDir  string
}

func setupE2EEnv(t *testing.T, dbName string) *e2eEnv {
	t.Helper()

	ctx := t.Context()
	backupDir := t.TempDir()

	agent := snmpmock.NewMockAgent(map[string]any{
		".1.3.6.1.2.1.1.1.0":     "Musubi-E2E-Spine-Switch",
		".1.3.6.1.2.1.2.2.1.7.1": 1,
	})
	agentAddr, err := agent.Start()
	require.NoError(t, err)
	t.Cleanup(agent.Stop)

	_, portStr, err := net.SplitHostPort(agentAddr)
	require.NoError(t, err)
	agentPort, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_pragma=foreign_keys(1)", dbName)
	entClient, err := database.NewClient(ctx, "sqlite3", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = entClient.Close() })

	require.NoError(t, database.SeedAdminUser(ctx, entClient))

	hub := notification.NewHub(256)
	stateRepo := state.NewRepository(func(tr types.StateTransition) {
		hub.Publish("state.transition", tr)
		dbCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = entClient.StateTransitionLog.Create().
			SetID(fmt.Sprintf("st-e2e-%d", time.Now().UnixNano())).
			SetTarget(tr.Target).
			SetStateKey(tr.StateKey).
			SetOldValue(tr.OldValue).
			SetNewValue(tr.NewValue).
			SetTrigger(tr.Trigger).
			Save(dbCtx)
	})

	gwServer, err := gateway.NewServer(entClient, hub, stateRepo)
	require.NoError(t, err)
	gwServer.BackupDir = backupDir

	apiTS := httptest.NewServer(gwServer.Engine)
	t.Cleanup(apiTS.Close)

	return &e2eEnv{
		agent:      agent,
		agentPort:  agentPort,
		apiServer:  apiTS,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		backupDir:  backupDir,
	}
}

func (e *e2eEnv) postJSON(t *testing.T, path string, payload any) (*http.Response, []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.apiServer.URL+path, bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	require.NoError(t, err)
	return resp, body
}

func (e *e2eEnv) getRaw(t *testing.T, path string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, e.apiServer.URL+path, nil)
	require.NoError(t, err)

	resp, err := e.httpClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	require.NoError(t, err)
	return resp, body
}

func TestE2E_FullOrchestrationAndBackupLifecycle(t *testing.T) {
	t.Parallel()

	env := setupE2EEnv(t, "e2e_full_stack")

	verifyHealthAndMetrics(t, env)
	provisionTargetAndPing(t, env)
	executeSNMPScenario(t, env)
	verifyBackupSecurityAndRestore(t, env)
}

func verifyHealthAndMetrics(t *testing.T, env *e2eEnv) {
	t.Helper()

	for _, ep := range []string{"/v1/system/healthz", "/v1/system/readyz", "/v1/system/healths", "/metrics"} {
		resp, body := env.getRaw(t, ep)
		assert.Equal(t, http.StatusOK, resp.StatusCode, "endpoint %s should return 200", ep)
		assert.NotEmpty(t, body)
	}
}

func provisionTargetAndPing(t *testing.T, env *e2eEnv) {
	t.Helper()

	resp, body := env.postJSON(t, "/v1/credentials", map[string]any{
		"name":      "e2e-v2c",
		"version":   "v2c",
		"community": "public",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))

	var cred struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &cred))
	require.NotEmpty(t, cred.ID)

	resp, body = env.postJSON(t, "/v1/targets", map[string]any{
		"name":          "spine1",
		"host":          "127.0.0.1",
		"port":          env.agentPort,
		"credential_id": cred.ID,
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))

	pingResp, pingBody := env.postJSON(t, "/v1/targets/spine1/ping", map[string]any{})
	require.Equal(t, http.StatusOK, pingResp.StatusCode, string(pingBody))

	listResp, listBody := env.getRaw(t, "/v1/targets")
	require.Equal(t, http.StatusOK, listResp.StatusCode)
	var listPayload struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(listBody, &listPayload))
	require.Len(t, listPayload.Items, 1)
	assert.Equal(t, "spine1", listPayload.Items[0].Name)
}

func executeSNMPScenario(t *testing.T, env *e2eEnv) {
	t.Helper()

	dslYAML := strings.Join([]string{
		"name: e2e-spine-toggle",
		"target_locks: [spine1]",
		"steps:",
		"  - id: s1_get_descr",
		"    target: spine1",
		"    action: action.snmp_get",
		"    params:",
		"      oid: \".1.3.6.1.2.1.1.1.0\"",
		"  - id: s2_set_down",
		"    target: spine1",
		"    action: action.snmp_set",
		"    params:",
		"      oid: \".1.3.6.1.2.1.2.2.1.7.1\"",
		"      type: int",
		"      value: 2",
		"teardown:",
		"  - id: teardown_up",
		"    target: spine1",
		"    action: action.snmp_set",
		"    params:",
		"      oid: \".1.3.6.1.2.1.2.2.1.7.1\"",
		"      type: int",
		"      value: 1",
	}, "\n")

	scResp, scBody := env.postJSON(t, "/v1/scenarios", map[string]any{
		"name":        "e2e-spine-toggle",
		"description": "E2E SNMP GET/SET/Teardown",
		"dsl_yaml":    dslYAML,
	})
	require.Equal(t, http.StatusCreated, scResp.StatusCode, string(scBody))

	runResp, runBody := env.postJSON(t, "/v1/scenarios/e2e-spine-toggle/runs", map[string]any{})
	require.Equal(t, http.StatusAccepted, runResp.StatusCode, string(runBody))

	var runRes struct {
		JobID string `json:"job_id"`
	}
	require.NoError(t, json.Unmarshal(runBody, &runRes))
	require.NotEmpty(t, runRes.JobID)

	var finalStatus string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		jResp, jBody := env.getRaw(t, "/v1/jobs/"+runRes.JobID)
		require.Equal(t, http.StatusOK, jResp.StatusCode)
		var j struct {
			Status string `json:"status"`
		}
		require.NoError(t, json.Unmarshal(jBody, &j))
		finalStatus = j.Status
		if finalStatus == types.JobStatusSuccess || finalStatus == types.JobStatusFailed {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	assert.Equal(t, types.JobStatusSuccess, finalStatus)

	val, ok := env.agent.GetOID(".1.3.6.1.2.1.2.2.1.7.1")
	require.True(t, ok)
	assert.EqualValues(t, 1, val)
}

func verifyBackupSecurityAndRestore(t *testing.T, env *e2eEnv) {
	t.Helper()

	resp, body := env.postJSON(t, "/v1/system/backups", map[string]any{})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(body))

	var backupRes struct {
		Filename    string `json:"filename"`
		DownloadURL string `json:"download_url"`
	}
	require.NoError(t, json.Unmarshal(body, &backupRes))
	require.NotEmpty(t, backupRes.Filename)
	require.NotEmpty(t, backupRes.DownloadURL)

	// Valid download succeeds
	dlResp, dlBody := env.getRaw(t, backupRes.DownloadURL)
	assert.Equal(t, http.StatusOK, dlResp.StatusCode)
	assert.NotEmpty(t, dlBody)

	// Malicious filename rejected
	badResp, _ := env.getRaw(t, "/v1/system/downloads/..etc.tar.gz")
	assert.Equal(t, http.StatusBadRequest, badResp.StatusCode)

	// Invalid extension rejected
	badExtResp, _ := env.getRaw(t, "/v1/system/downloads/secret.zip")
	assert.Equal(t, http.StatusBadRequest, badExtResp.StatusCode)

	// Restore archive atomically
	restoreResp, restoreBody := env.postJSON(t, "/v1/system/restores", map[string]any{
		"archive_path": backupRes.Filename,
	})
	require.Equal(t, http.StatusOK, restoreResp.StatusCode, string(restoreBody))

	var rRes struct {
		Restored    bool `json:"restored"`
		TablesCount int  `json:"tables_count"`
	}
	require.NoError(t, json.Unmarshal(restoreBody, &rRes))
	assert.True(t, rRes.Restored)
	assert.Equal(t, 9, rRes.TablesCount)
}

func TestE2E_TargetDrainAndGuardrails(t *testing.T) {
	t.Parallel()

	env := setupE2EEnv(t, "e2e_drain_guardrails")

	resp, body := env.postJSON(t, "/v1/credentials", map[string]any{
		"name":      "drain-v2c",
		"version":   "v2c",
		"community": "public",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))

	var cred struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &cred))

	resp, body = env.postJSON(t, "/v1/targets", map[string]any{
		"name":          "leaf1",
		"host":          "127.0.0.1",
		"port":          env.agentPort,
		"credential_id": cred.ID,
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))

	// Put target into DRAIN mode
	drainResp, drainBody := env.postJSON(t, "/v1/targets/leaf1/drain", map[string]any{})
	require.Equal(t, http.StatusAccepted, drainResp.StatusCode, string(drainBody))

	// Register scenario targeting drained leaf1
	dslYAML := "name: drain-test\ntarget_locks: [leaf1]\nsteps:\n  - id: s1\n    target: leaf1\n    action: action.snmp_get\n    params:\n      oid: \".1.3.6.1.2.1.1.1.0\"\n"
	scResp, scBody := env.postJSON(t, "/v1/scenarios", map[string]any{
		"name":        "drain-test",
		"description": "Should fail preflight on drained target",
		"dsl_yaml":    dslYAML,
	})
	require.Equal(t, http.StatusCreated, scResp.StatusCode, string(scBody))

	// Attempting to run scenario on drained target must be rejected
	runResp, _ := env.postJSON(t, "/v1/scenarios/drain-test/runs", map[string]any{})
	assert.GreaterOrEqual(t, runResp.StatusCode, http.StatusBadRequest)
}
