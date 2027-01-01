package gin

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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

	res, err = n.Readdir(1)

	require.ErrorIs(t, err, io.EOF)
	assert.Nil(t, res)
}

func TestOnlyFilesFS_Open_hidesDirectoriesWithoutIndex(t *testing.T) {
	root := t.TempDir()
	withoutIndex := filepath.Join(root, "secret")
	require.NoError(t, os.Mkdir(withoutIndex, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(withoutIndex, "data.txt"), []byte("x"), 0o600))
	withIndex := filepath.Join(root, "public")
	require.NoError(t, os.Mkdir(withIndex, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(withIndex, "index.html"), []byte("index"), 0o600))

	fs := Dir(root, false)

	f, err := fs.Open("/secret")
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Nil(t, f)

	f, err = fs.Open("/public")
	require.NoError(t, err)
	defer f.Close()
	assert.Implements(t, (*http.File)(nil), f)

	handler := http.FileServer(fs)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/secret/", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/public/", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "index", w.Body.String())
}

func TestOnlyFilesFS_Open_hidesDirectoryWithIndexDirectory(t *testing.T) {
	root := t.TempDir()
	indexDir := filepath.Join(root, "leak", "index.html")
	require.NoError(t, os.MkdirAll(indexDir, 0o755))

	fs := Dir(root, false)

	f, err := fs.Open("/leak")
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Nil(t, f)

	handler := http.FileServer(fs)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/leak/", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

type stubFile struct {
	info    os.FileInfo
	statErr error
	closed  bool
}

func (f *stubFile) Close() error                       { f.closed = true; return nil }
func (f *stubFile) Read(_ []byte) (int, error)         { return 0, io.EOF }
func (f *stubFile) Seek(_ int64, _ int) (int64, error) { return 0, nil }
func (f *stubFile) Readdir(_ int) ([]os.FileInfo, error) {
	return nil, nil
}
func (f *stubFile) Stat() (os.FileInfo, error) { return f.info, f.statErr }

func TestOnlyFilesFS_Open_closesFilesWhenIndexIsNotRegular(t *testing.T) {
	dirInfo, err := os.Stat(t.TempDir())
	require.NoError(t, err)

	cases := []struct {
		name       string
		indexInfo  os.FileInfo
		indexError error
	}{
		{name: "index is directory", indexInfo: dirInfo},
		{name: "index stat fails", indexError: errors.New("stat")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := &stubFile{info: dirInfo}
			index := &stubFile{info: tc.indexInfo, statErr: tc.indexError}
			mockFS := &mockFileSystem{
				open: func(name string) (http.File, error) {
					if name == "/dir/index.html" {
						return index, nil
					}
					return dir, nil
				},
			}
			fs := &OnlyFilesFS{FileSystem: mockFS}

			f, err := fs.Open("/dir")

			require.ErrorIs(t, err, os.ErrNotExist)
			assert.Nil(t, f)
			assert.True(t, dir.closed)
			assert.True(t, index.closed)
		})
	}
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
	withoutIndex := filepath.Join(dir, "secret")
	require.NoError(t, os.Mkdir(withoutIndex, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(withoutIndex, "data.txt"), []byte("x"), 0o600))
	indexDir := filepath.Join(dir, "indexdir", "index.html")
	require.NoError(t, os.MkdirAll(indexDir, 0o700))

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

			w = PerformRequest(router, http.MethodGet, "/assets/secret/")
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.NotContains(t, w.Body.String(), "data.txt")

			w = PerformRequest(router, http.MethodGet, "/assets/indexdir/")
			assert.Equal(t, http.StatusNotFound, w.Code)
		})
	}
}
