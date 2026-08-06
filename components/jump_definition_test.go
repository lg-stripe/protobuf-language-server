package components

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lasorda/protobuf-language-server/go-lsp/lsp/defines"
	"github.com/lasorda/protobuf-language-server/proto/parser"
)

func Test_getWord(t *testing.T) {
	type args struct {
		line       string
		idx        int
		includeDot bool
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "word in middle of rpc line",
			args: args{
				// cursor is right here                            |
				line:       "rpc MethodName(SearchDashboardReq) returns (SearchDashboardResp) {",
				idx:        38,
				includeDot: false,
			},
			want: "returns",
		},
		{
			name: "type in rpc parameter",
			args: args{
				// cursor is right here           |
				line:       "rpc MethodName(SearchDashboardReq) returns (SearchDashboardResp) {",
				idx:        21,
				includeDot: false,
			},
			want: "SearchDashboardReq",
		},
		{
			name: "cursor on closing parenthesis",
			args: args{
				// cursor is right here                        |
				line:       "rpc MethodName(SearchDashboardReq) returns (SearchDashboardResp) {",
				idx:        34,
				includeDot: false,
			},
			want: "",
		},
		{
			name: "qualified name without dot",
			args: args{
				// cursor is right here                                           |
				line:       "rpc MethodName(SearchDashboardReq) returns (google.protobuf.Empty) {",
				idx:        53,
				includeDot: false,
			},
			want: "protobuf",
		},
		{
			name: "qualified name with dot",
			args: args{
				// cursor is right here                                           |
				line:       "rpc MethodName(SearchDashboardReq) returns (google.protobuf.Empty) {",
				idx:        53,
				includeDot: true,
			},
			want: "google.protobuf.Empty",
		},
		// Additional edge case tests
		{
			name: "empty line",
			args: args{
				line:       "",
				idx:        0,
				includeDot: false,
			},
			want: "",
		},
		{
			name: "negative index clamps to 0",
			args: args{
				line:       "message Foo",
				idx:        -5,
				includeDot: false,
			},
			want: "message",
		},
		{
			name: "index past end of line",
			args: args{
				line:       "Foo",
				idx:        100,
				includeDot: false,
			},
			want: "Foo",
		},
		{
			name: "word at start of line",
			args: args{
				line:       "message Request {",
				idx:        0,
				includeDot: false,
			},
			want: "message",
		},
		{
			name: "word at end of line",
			args: args{
				line:       "  string name",
				idx:        12,
				includeDot: false,
			},
			want: "name",
		},
		{
			name: "underscore in identifier",
			args: args{
				line:       "  my_field_name = 1;",
				idx:        5,
				includeDot: false,
			},
			want: "my_field_name",
		},
		{
			name: "cursor on whitespace",
			args: args{
				line:       "message   Request",
				idx:        8,
				includeDot: false,
			},
			want: "",
		},
		{
			name: "single char word",
			args: args{
				line:       "a = 1",
				idx:        0,
				includeDot: false,
			},
			want: "a",
		},
		{
			name: "number in identifier",
			args: args{
				line:       "field1 int32 = 1",
				idx:        3,
				includeDot: false,
			},
			want: "field1",
		},
	}
	for i, tt := range tests {
		name := tt.name
		if name == "" {
			name = fmt.Sprint(i)
		}
		t.Run(name, func(t *testing.T) {
			if got := getWord(tt.args.line, tt.args.idx, tt.args.includeDot); got != tt.want {
				t.Errorf("getWord() = '%v', want '%v'", got, tt.want)
			}
		})
	}
}

func Test_qualifierReferencesPackage(t *testing.T) {
	tests := []struct {
		name         string
		queryPkg     string
		candidatePkg string
		currentPkg   string
		want         bool
	}{
		{
			name:         "fully qualified name matches exactly",
			queryPkg:     "google.protobuf",
			candidatePkg: "google.protobuf",
			currentPkg:   "myapp.service",
			want:         true,
		},
		{
			name:         "same package prefix allows short reference",
			queryPkg:     "some.dependency",
			candidatePkg: "common.some.dependency",
			currentPkg:   "common.user",
			want:         true,
		},
		{
			name:         "different package prefix",
			queryPkg:     "some.dependency",
			candidatePkg: "other.some.dependency",
			currentPkg:   "common.user",
			want:         false,
		},
		{
			name:         "nested package in same hierarchy",
			queryPkg:     "models",
			candidatePkg: "myapp.service.models",
			currentPkg:   "myapp.service",
			want:         true,
		},
		{
			name:         "current package equals prefix",
			queryPkg:     "types",
			candidatePkg: "myapp.types",
			currentPkg:   "myapp",
			want:         true,
		},
		{
			name:         "empty query matches nothing",
			queryPkg:     "",
			candidatePkg: "some.package",
			currentPkg:   "other.package",
			want:         false,
		},
		{
			name:         "same package references itself",
			queryPkg:     "myapp",
			candidatePkg: "myapp",
			currentPkg:   "myapp",
			want:         true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := qualifierReferencesPackage(tt.queryPkg, tt.candidatePkg, tt.currentPkg); got != tt.want {
				t.Errorf("qualifierReferencesPackage(%q, %q, %q) = %v, want %v",
					tt.queryPkg, tt.candidatePkg, tt.currentPkg, got, tt.want)
			}
		})
	}
}

func newMockProtoFile(t *testing.T, uri, src string) *mockProtoFile {
	t.Helper()
	p, err := parser.ParseProto(defines.DocumentUri(uri), strings.NewReader(src))
	if err != nil {
		t.Fatalf("ParseProto: %v", err)
	}
	return &mockProtoFile{
		uri:   defines.DocumentUri(uri),
		data:  []byte(src),
		proto: p,
	}
}

func Test_searchNestedTypePath(t *testing.T) {
	const src = `syntax = "proto3";
message Outer {
  message Inner { string value = 1; }
  enum Status { UNKNOWN = 0; }
  Inner field = 1;
}
message A {
  message B {
    message C { string x = 1; }
  }
}
`
	tests := []struct {
		name      string
		path      string
		wantName  string
		wantType  string
		wantFound bool
	}{
		{
			name:      "Outer.Inner resolves to nested message",
			path:      "Outer.Inner",
			wantName:  "Inner",
			wantType:  DefinitionTypeMessage,
			wantFound: true,
		},
		{
			name:      "Outer.Status resolves to nested enum",
			path:      "Outer.Status",
			wantName:  "Status",
			wantType:  DefinitionTypeEnum,
			wantFound: true,
		},
		{
			name:      "three-level path A.B.C",
			path:      "A.B.C",
			wantName:  "C",
			wantType:  DefinitionTypeMessage,
			wantFound: true,
		},
		{
			name:      "two-level path A.B",
			path:      "A.B",
			wantName:  "B",
			wantType:  DefinitionTypeMessage,
			wantFound: true,
		},
		{
			name:      "unknown outer message returns not found",
			path:      "NoSuch.Inner",
			wantFound: false,
		},
		{
			name:      "unknown nested name returns not found",
			path:      "Outer.NoSuch",
			wantFound: false,
		},
		{
			name:      "single component returns not found",
			path:      "Outer",
			wantFound: false,
		},
	}

	f := newMockProtoFile(t, "file:///test.proto", src)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := searchNestedTypePath(f, tt.path)
			if !tt.wantFound {
				if err == nil && len(result) > 0 {
					t.Errorf("searchNestedTypePath(%q) found result, want not found", tt.path)
				}
				return
			}
			if err != nil {
				t.Fatalf("searchNestedTypePath(%q) error: %v", tt.path, err)
			}
			if len(result) == 0 {
				t.Fatalf("searchNestedTypePath(%q) returned no results", tt.path)
			}
			sym := result[0]
			if sym.Type != tt.wantType {
				t.Errorf("Type = %q, want %q", sym.Type, tt.wantType)
			}
			switch tt.wantType {
			case DefinitionTypeMessage:
				if sym.Message == nil || sym.Message.Protobuf().Name != tt.wantName {
					t.Errorf("Message.Name = %q, want %q", sym.Message.Protobuf().Name, tt.wantName)
				}
			case DefinitionTypeEnum:
				if sym.Enum == nil || sym.Enum.Protobuf().Name != tt.wantName {
					t.Errorf("Enum.Name = %q, want %q", sym.Enum.Protobuf().Name, tt.wantName)
				}
			}
		})
	}
}
