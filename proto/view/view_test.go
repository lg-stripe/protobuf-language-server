package view

import (
	"bytes"
	"fmt"
	"sync"
	"testing"

	"github.com/lasorda/protobuf-language-server/go-lsp/lsp/defines"
	"github.com/lasorda/protobuf-language-server/proto/parser"
	"github.com/stretchr/testify/require"
)

func Test_view_GetDocumentUriFromImportPath(t *testing.T) {
	type args struct {
	}
	tests := []struct {
		name          string
		existingFiles []string
		settings      Settings
		cwd           defines.DocumentUri
		import_name   string
		want          defines.DocumentUri
		wantErr       error
	}{
		{
			name: "import is found when it's base directory is inside project root",
			existingFiles: []string{
				"/project-dir/api/my-service.proto",
				"/project-dir/google/protobuf/empty.proto",
			},
			cwd:         defines.DocumentUri("file:///project-dir/api/my-service.proto"),
			import_name: "google/protobuf/empty.proto",

			want:    defines.DocumentUri("file:///project-dir/google/protobuf/empty.proto"),
			wantErr: nil,
		},
		{
			name: "import is not found when it's in some sub-directory",
			existingFiles: []string{
				"/project-dir/api/my-service.proto",
				"/project-dir/protobuf-dependencies/google/protobuf/empty.proto",
			},
			cwd:         defines.DocumentUri("file:///project-dir/api/my-service.proto"),
			import_name: "google/protobuf/empty.proto",

			want:    defines.DocumentUri(""),
			wantErr: ErrNotFound,
		},
		{
			name: "all sub-directories set via settings.additional-proto-dirs are searched for proto definitions",
			existingFiles: []string{
				"/project-dir/api/my-service.proto",
				"/project-dir/protobuf-dependencies/google/protobuf/empty.proto",
			},
			settings: Settings{
				AdditionalProtoDirs: []string{"protobuf-dependencies"},
			},
			cwd:         defines.DocumentUri("file:///project-dir/api/my-service.proto"),
			import_name: "google/protobuf/empty.proto",

			want:    defines.DocumentUri("file:///project-dir/protobuf-dependencies/google/protobuf/empty.proto"),
			wantErr: nil,
		},
	}
	for i, tt := range tests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			mockFS := &MockFS{ExistingFiles: tt.existingFiles}

			v := &view{fs: mockFS, settings: tt.settings}

			got, err := v.GetDocumentUriFromImportPath(tt.cwd, tt.import_name)
			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.want, got)
		})
	}
}

// mustParseProto parses a proto source string, failing the test on error.
func mustParseProto(t *testing.T, src string) parser.Proto {
	t.Helper()
	p, err := parser.ParseProto("test", bytes.NewBufferString(src))
	require.NoError(t, err)
	return p
}

// newTestView builds a minimal view with a mock FS covering the given paths.
func newTestView(existingFiles []string) *view {
	return &view{
		filesByURI:  make(map[defines.DocumentUri]ProtoFile),
		filesByBase: make(map[string][]ProtoFile),
		fileMu:      &sync.RWMutex{},
		openFiles:   make(map[defines.DocumentUri]bool),
		openFileMu:  &sync.RWMutex{},
		pbHeaders:   make(map[defines.DocumentUri][]string),
		fs:          &MockFS{ExistingFiles: existingFiles},
	}
}

// addCachedFile inserts a proto file directly into filesByURI (simulating a
// lazy-loaded import that was never explicitly opened by the editor).
func addCachedFile(v *view, uri defines.DocumentUri, proto parser.Proto) {
	v.filesByURI[uri] = &protoFile{
		File:  &file{document_uri: uri},
		proto: proto,
	}
}

// markOpen records a URI in openFiles (simulating textDocument/didOpen).
func markOpen(v *view, uri defines.DocumentUri) {
	v.openFiles[uri] = true
}

func Test_view_evictUnreferencedImports(t *testing.T) {
	const (
		uriA = defines.DocumentUri("file:///project/a.proto")
		uriB = defines.DocumentUri("file:///project/b.proto")
		uriC = defines.DocumentUri("file:///project/c.proto")
	)

	protoWithImport := func(t *testing.T, importPath string) parser.Proto {
		t.Helper()
		return mustParseProto(t, fmt.Sprintf(`syntax = "proto3"; import "%s";`, importPath))
	}
	protoNoImports := func(t *testing.T) parser.Proto {
		t.Helper()
		return mustParseProto(t, `syntax = "proto3";`)
	}

	t.Run("evicts import file when its only opener is closed", func(t *testing.T) {
		v := newTestView([]string{"/project/a.proto", "/project/b.proto"})

		// A is open and imports B; B was lazy-loaded into the cache.
		markOpen(v, uriA)
		addCachedFile(v, uriA, protoWithImport(t, "b.proto"))
		addCachedFile(v, uriB, protoNoImports(t))

		// Close A.
		delete(v.openFiles, uriA)
		delete(v.filesByURI, uriA)

		v.evictUnreferencedImports()

		require.NotContains(t, v.filesByURI, uriA)
		require.NotContains(t, v.filesByURI, uriB, "B should be evicted — nothing open imports it")
	})

	t.Run("retains shared import when another opener is still open", func(t *testing.T) {
		v := newTestView([]string{"/project/a.proto", "/project/b.proto", "/project/c.proto"})

		// Both A and B are open; both import C.
		markOpen(v, uriA)
		markOpen(v, uriB)
		addCachedFile(v, uriA, protoWithImport(t, "c.proto"))
		addCachedFile(v, uriB, protoWithImport(t, "c.proto"))
		addCachedFile(v, uriC, protoNoImports(t))

		// Close A.
		delete(v.openFiles, uriA)
		delete(v.filesByURI, uriA)

		v.evictUnreferencedImports()

		require.Contains(t, v.filesByURI, uriB)
		require.Contains(t, v.filesByURI, uriC, "C should be retained — B still imports it")
	})

	t.Run("evicts transitive imports when the root opener is closed", func(t *testing.T) {
		v := newTestView([]string{"/project/a.proto", "/project/b.proto", "/project/c.proto"})

		// A imports B; B imports C.
		markOpen(v, uriA)
		addCachedFile(v, uriA, protoWithImport(t, "b.proto"))
		addCachedFile(v, uriB, protoWithImport(t, "c.proto"))
		addCachedFile(v, uriC, protoNoImports(t))

		// Close A.
		delete(v.openFiles, uriA)
		delete(v.filesByURI, uriA)

		v.evictUnreferencedImports()

		require.NotContains(t, v.filesByURI, uriB, "B should be evicted")
		require.NotContains(t, v.filesByURI, uriC, "C should be evicted")
	})

	t.Run("evicts all cached files when no files are open", func(t *testing.T) {
		v := newTestView([]string{"/project/a.proto", "/project/b.proto"})

		addCachedFile(v, uriA, protoNoImports(t))
		addCachedFile(v, uriB, protoNoImports(t))
		// openFiles is empty.

		v.evictUnreferencedImports()

		require.Empty(t, v.filesByURI)
	})
}
