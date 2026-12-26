package gin

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockFileSystem struct {
	open func(name string) (http.File, error)
}

func (m *mockFileSystem) Open(name string) (http.File, error) {
	return m.open(name)
}

func TestOnlyFilesFS_Open(t *testing.T) {
	var testFile *os.File
	mockFS := &mockFileSystem{
		open: func(name string) (http.File, error) {
			return testFile, nil
		},
	}
	fs := &OnlyFilesFS{FileSystem: mockFS}

	file, err := fs.Open("foo")

	require.NoError(t, err)
	assert.Equal(t, testFile, file.(neutralizedReaddirFile).File)
}

func TestOnlyFilesFS_Open_err(t *testing.T) {
	testError := errors.New("mock")
	mockFS := &mockFileSystem{
		open: func(_ string) (http.File, error) {
			return nil, testError
		},
	}
	fs := &OnlyFilesFS{FileSystem: mockFS}

	file, err := fs.Open("foo")

	require.ErrorIs(t, err, testError)
	assert.Nil(t, file)
}

func Test_neuteredReaddirFile_Readdir(t *testing.T) {
	n := neutralizedReaddirFile{}

	res, err := n.Readdir(0)

	require.NoError(t, err)
	assert.Nil(t, res)
}

func TestDir_listDirectory(t *testing.T) {
	testRoot := "foo"
	fs := Dir(testRoot, true)

	assert.Equal(t, http.Dir(testRoot), fs)
}

func TestDir(t *testing.T) {
	testRoot := "foo"
	fs := Dir(testRoot, false)

	assert.Equal(t, &OnlyFilesFS{FileSystem: http.Dir(testRoot)}, fs)
}

func TestStaticFSOnlyFilesFS(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0o600))
	withIndex := filepath.Join(dir, "withindex")
	require.NoError(t, os.Mkdir(withIndex, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(withIndex, "index.html"), []byte("index"), 0o600))

	cases := []struct {
		name string
		fs   http.FileSystem
	}{
		{name: "value", fs: OnlyFilesFS{FileSystem: http.Dir(dir)}},
		{name: "pointer", fs: &OnlyFilesFS{FileSystem: http.Dir(dir)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := New()
			router.StaticFS("/assets", tc.fs)

			w := PerformRequest(router, http.MethodGet, "/assets/")
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.NotContains(t, w.Body.String(), "hello.txt")

			w = PerformRequest(router, http.MethodHead, "/assets/")
			assert.Equal(t, http.StatusNotFound, w.Code)

			w = PerformRequest(router, http.MethodGet, "/assets/hello.txt")
			assert.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, "hello", w.Body.String())

			w = PerformRequest(router, http.MethodGet, "/assets/withindex/")
			assert.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, "index", w.Body.String())

			w = PerformRequest(router, http.MethodGet, "/assets/missing.txt")
			assert.Equal(t, http.StatusNotFound, w.Code)
		})
	}
}
