//go:build !windows

// 校验用户主目录枚举与用户数据删除
// 创建日期：2026-12-05
// 修改日期：2026-12-08

package cleanup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListUserHomesReturnsOnlyDirectoriesWithLibrary(t *testing.T) {
	usersRoot := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(usersRoot, "alice", "Library"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(usersRoot, "bob", "Documents"), 0o755))
	writeTestFile(t, filepath.Join(usersRoot, "carol", "Library"))
	writeTestFile(t, filepath.Join(usersRoot, ".localized"))

	homes, err := listUserHomes(usersRoot)

	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(usersRoot, "alice")}, homes)
}

func TestListUserHomesMissingRootReturnsEmpty(t *testing.T) {
	homes, err := listUserHomes(filepath.Join(t.TempDir(), "Users"))

	require.NoError(t, err)
	assert.Empty(t, homes)
}

func TestListUserHomesReportsUnreadableRoot(t *testing.T) {
	notDirectory := filepath.Join(t.TempDir(), "Users")
	writeTestFile(t, notDirectory)

	_, err := listUserHomes(notDirectory)

	require.Error(t, err)
}

func TestRemoveUserDataDeletesEveryUserDeskLinkPath(t *testing.T) {
	state := newDeployment(t)
	current := newCleaner(state.options(&fakeRunner{}))

	current.removeUserData(context.Background())

	assert.Empty(t, current.failures)
	assertPathsRemoved(t, state.userPaths)
	assertPathsKept(t, state.preservedPaths)
}

func TestRemoveUserDataRecordsFailureWhenUsersRootUnreadable(t *testing.T) {
	notDirectory := filepath.Join(t.TempDir(), "Users")
	writeTestFile(t, notDirectory)
	state := newDeployment(t)
	options := state.options(&fakeRunner{})
	options.UsersRoot = notDirectory
	current := newCleaner(options)

	current.removeUserData(context.Background())

	require.Len(t, current.failures, 1)
	assert.Equal(t, stepRemoveUserData, current.failures[0].Step)
}

func TestNewCleanerDefaultsUsersRootUnderLayoutRoot(t *testing.T) {
	state := newDeployment(t)

	current := newCleaner(Options{Layout: state.layout, Runner: &fakeRunner{}})

	assert.Equal(t, state.usersRoot, current.usersRoot)
}

func TestRemoveUserDataDeletesLoginItemPlistOfEveryUser(t *testing.T) {
	state := newDeployment(t)
	loginItemPaths := []string{}
	otherAgentPaths := []string{}

	for _, home := range state.rootsOfAllUsers {
		loginItemPath := filepath.Join(home, "Library", "LaunchAgents", "com.desklink.desktop.plist")
		otherAgentPath := filepath.Join(home, "Library", "LaunchAgents", "com.example.other.plist")
		writeTestFile(t, loginItemPath)
		writeTestFile(t, otherAgentPath)
		loginItemPaths = append(loginItemPaths, loginItemPath)
		otherAgentPaths = append(otherAgentPaths, otherAgentPath)
	}

	current := newCleaner(state.options(&fakeRunner{}))

	current.removeUserData(context.Background())

	assert.Empty(t, current.failures)
	assertPathsRemoved(t, loginItemPaths)
	assertPathsKept(t, otherAgentPaths)
}

func TestRemoveUserDataWithoutLoginItemPlistReportsNoFailure(t *testing.T) {
	state := newDeployment(t)
	current := newCleaner(state.options(&fakeRunner{}))

	current.removeUserData(context.Background())

	assert.Empty(t, current.failures)
	for _, home := range state.rootsOfAllUsers {
		assert.NoFileExists(t, filepath.Join(home, "Library", "LaunchAgents", "com.desklink.desktop.plist"))
	}
}
