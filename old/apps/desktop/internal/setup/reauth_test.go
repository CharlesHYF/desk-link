// 更新后重新授权判定与权限状态文件读写测试
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errStoreBroken = errors.New("状态存储不可用")

type failingReauthStore struct{}

func (failingReauthStore) Load() (ReauthState, bool, error) {
	return ReauthState{}, false, errStoreBroken
}

func (failingReauthStore) Save(ReauthState) error {
	return errStoreBroken
}

// loadStoredState 读取服务当前保存的状态文件。
func loadStoredState(t *testing.T, service *Service) (ReauthState, bool) {
	t.Helper()

	state, isFound, err := service.ReauthStore.Load()
	require.NoError(t, err)

	return state, isFound
}

// seedState 写入一条已有的权限状态。
func seedState(t *testing.T, service *Service, state ReauthState) {
	t.Helper()

	require.NoError(t, service.ReauthStore.Save(state))
}

func queryReauthRequired(t *testing.T, service *Service) bool {
	t.Helper()

	response, err := service.GetPermissionStatus(context.Background())
	require.NoError(t, err)

	return response.IsReauthRequired
}

func TestFirstRunDoesNotPromptAndRecordsState(t *testing.T) {
	testCases := []struct {
		name               string
		screenRecording    string
		expectedAllGranted bool
	}{
		{name: "首次运行全部授权", screenRecording: PermissionGranted, expectedAllGranted: true},
		{name: "首次运行缺权限", screenRecording: PermissionMissing, expectedAllGranted: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			service, _, probe := newTestService(t)
			probe.screenRecording = testCase.screenRecording

			isRequired := queryReauthRequired(t, service)

			assert.False(t, isRequired)
			state, isFound := loadStoredState(t, service)
			require.True(t, isFound)
			assert.Equal(t, ReauthState{SignatureIdentity: testAppVersion, WasAllGranted: testCase.expectedAllGranted}, state)
		})
	}
}

func TestVersionChangeWithLostPermissionRequiresReauth(t *testing.T) {
	service, _, probe := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: true})
	probe.input = PermissionMissing

	assert.True(t, queryReauthRequired(t, service))
	assert.True(t, queryReauthRequired(t, service))
	state, _ := loadStoredState(t, service)
	assert.Equal(t, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: true}, state)
}

func TestAcknowledgeReauthStopsPrompt(t *testing.T) {
	service, _, probe := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: true})
	probe.screenRecording = PermissionMissing
	require.True(t, queryReauthRequired(t, service))

	require.NoError(t, service.AcknowledgeReauth(context.Background()))

	assert.False(t, queryReauthRequired(t, service))
	state, _ := loadStoredState(t, service)
	assert.Equal(t, ReauthState{SignatureIdentity: testAppVersion, WasAllGranted: false}, state)
}

func TestAcknowledgeReauthWhenAllGrantedKeepsBaseline(t *testing.T) {
	service, _, _ := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: true})

	require.NoError(t, service.AcknowledgeReauth(context.Background()))

	state, _ := loadStoredState(t, service)
	assert.Equal(t, ReauthState{SignatureIdentity: testAppVersion, WasAllGranted: true}, state)
}

func TestSameVersionMissingPermissionDoesNotPrompt(t *testing.T) {
	service, _, probe := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: testAppVersion, WasAllGranted: true})
	probe.input = PermissionMissing

	assert.False(t, queryReauthRequired(t, service))
}

func TestVersionChangeWithoutPreviousFullGrantDoesNotPrompt(t *testing.T) {
	service, _, probe := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: false})
	probe.screenRecording = PermissionMissing

	assert.False(t, queryReauthRequired(t, service))
}

func TestVersionChangeWithAllGrantedUpdatesBaseline(t *testing.T) {
	service, _, _ := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: true})

	assert.False(t, queryReauthRequired(t, service))
	state, _ := loadStoredState(t, service)
	assert.Equal(t, ReauthState{SignatureIdentity: testAppVersion, WasAllGranted: true}, state)
}

func TestRegrantedPermissionClearsPrompt(t *testing.T) {
	service, _, probe := newTestService(t)
	seedState(t, service, ReauthState{SignatureIdentity: "0.9.0", WasAllGranted: true})
	probe.input = PermissionMissing
	require.True(t, queryReauthRequired(t, service))

	probe.input = PermissionGranted

	assert.False(t, queryReauthRequired(t, service))
	probe.input = PermissionMissing
	assert.False(t, queryReauthRequired(t, service))
}

func TestCorruptedStateFileTreatedAsFirstRun(t *testing.T) {
	corruptedContents := []string{"{broken", "", "[]", `{"signatureIdentity": 3}`, "{}"}

	for _, corruptedContent := range corruptedContents {
		t.Run(corruptedContent, func(t *testing.T) {
			service, _, probe := newTestService(t)
			statePath := service.ReauthStore.(*FileReauthStore).path
			require.NoError(t, os.MkdirAll(filepath.Dir(statePath), 0o755))
			require.NoError(t, os.WriteFile(statePath, []byte(corruptedContent), 0o644))
			probe.screenRecording = PermissionMissing

			isRequired := queryReauthRequired(t, service)

			assert.False(t, isRequired)
			state, isFound := loadStoredState(t, service)
			require.True(t, isFound)
			assert.Equal(t, ReauthState{SignatureIdentity: testAppVersion, WasAllGranted: false}, state)
		})
	}
}

func TestFileReauthStoreRoundTripAndFormat(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "nested", "permission-state.json")
	store := NewFileReauthStore(statePath)

	_, isFoundBefore, err := store.Load()
	require.NoError(t, err)
	assert.False(t, isFoundBefore)

	require.NoError(t, store.Save(ReauthState{SignatureIdentity: "1.2.3", WasAllGranted: true}))
	require.NoError(t, store.Save(ReauthState{SignatureIdentity: "1.2.4", WasAllGranted: false}))

	state, isFound, err := store.Load()
	require.NoError(t, err)
	require.True(t, isFound)
	assert.Equal(t, ReauthState{SignatureIdentity: "1.2.4", WasAllGranted: false}, state)

	content, err := os.ReadFile(statePath)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(content, &fields))
	assert.Equal(t, map[string]any{"signatureIdentity": "1.2.4", "wasAllGranted": false}, fields)

	entries, err := os.ReadDir(filepath.Dir(statePath))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "permission-state.json", entries[0].Name())
}

func TestFileReauthStoreLoadReturnsReadFailure(t *testing.T) {
	store := NewFileReauthStore(t.TempDir())

	_, isFound, err := store.Load()

	require.Error(t, err)
	assert.False(t, isFound)
}

func TestFileReauthStoreSaveReturnsFailureWhenDirectoryBlocked(t *testing.T) {
	blockerPath := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blockerPath, []byte("x"), 0o644))
	store := NewFileReauthStore(filepath.Join(blockerPath, "permission-state.json"))

	err := store.Save(ReauthState{SignatureIdentity: "1.0.0"})

	require.Error(t, err)
}

func TestResolveReauthStatePathUsesUserConfigDir(t *testing.T) {
	configDir, err := os.UserConfigDir()
	require.NoError(t, err)

	statePath := resolveReauthStatePath()

	assert.True(t, strings.HasPrefix(statePath, configDir))
	assert.Equal(t, filepath.Join("DeskLink", "permission-state.json"), strings.TrimPrefix(statePath, configDir+string(filepath.Separator)))
}
