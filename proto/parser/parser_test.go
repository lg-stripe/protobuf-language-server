package parser

import (
	"strings"
	"testing"

	"github.com/lasorda/protobuf-language-server/go-lsp/lsp/defines"
)

const nestedProtoSrc = `syntax = "proto3";
message Outer {
  message Inner { string value = 1; }
  enum Status { UNKNOWN = 0; }
  oneof kind { string str_val = 2; }
  map<string, string> map_field = 3;
  Inner normal_field = 4;
}
`

func parseTestProto(t *testing.T, src string) Proto {
	t.Helper()
	p, err := ParseProto(defines.DocumentUri("test.proto"), strings.NewReader(src))
	if err != nil {
		t.Fatalf("ParseProto: %v", err)
	}
	return p
}

func TestGetNestedMessageByName_Populated(t *testing.T) {
	p := parseTestProto(t, nestedProtoSrc)

	outer, ok := p.GetMessageByName("Outer")
	if !ok {
		t.Fatal("Outer message not found")
	}

	inner, ok := outer.GetNestedMessageByName("Inner")
	if !ok {
		t.Fatal("GetNestedMessageByName(Inner) = false, want true")
	}
	if inner.Protobuf().Name != "Inner" {
		t.Errorf("nested message name = %q, want %q", inner.Protobuf().Name, "Inner")
	}
}

func TestGetNestedEnumByName_Populated(t *testing.T) {
	p := parseTestProto(t, nestedProtoSrc)

	outer, ok := p.GetMessageByName("Outer")
	if !ok {
		t.Fatal("Outer message not found")
	}

	status, ok := outer.GetNestedEnumByName("Status")
	if !ok {
		t.Fatal("GetNestedEnumByName(Status) = false, want true")
	}
	if status.Protobuf().Name != "Status" {
		t.Errorf("nested enum name = %q, want %q", status.Protobuf().Name, "Status")
	}
}

func TestGetAllParentMessage_NormalFieldLine(t *testing.T) {
	p := parseTestProto(t, nestedProtoSrc)

	outer, ok := p.GetMessageByName("Outer")
	if !ok {
		t.Fatal("Outer message not found")
	}

	fields := outer.Fields()
	if len(fields) == 0 {
		t.Fatal("expected at least one normal field in Outer")
	}
	line := fields[0].ProtoField.Position.Line

	parents := p.GetAllParentMessage(line)
	if !containsMessageNamed(parents, "Inner") {
		t.Errorf("GetAllParentMessage(%d) does not contain Inner; got %v", line, messageNames(parents))
	}
}

func TestGetAllParentMessage_OneofFieldLine(t *testing.T) {
	p := parseTestProto(t, nestedProtoSrc)

	outer, ok := p.GetMessageByName("Outer")
	if !ok {
		t.Fatal("Outer message not found")
	}

	oneofs := outer.Oneofs()
	if len(oneofs) == 0 {
		t.Fatal("expected at least one oneof in Outer")
	}
	line := oneofs[0].Protobuf().Position.Line

	parents := p.GetAllParentMessage(line)
	if !containsMessageNamed(parents, "Inner") {
		t.Errorf("GetAllParentMessage(%d) for oneof line does not contain Inner; got %v", line, messageNames(parents))
	}
}

func TestGetAllParentMessage_MapFieldLine(t *testing.T) {
	p := parseTestProto(t, nestedProtoSrc)

	outer, ok := p.GetMessageByName("Outer")
	if !ok {
		t.Fatal("Outer message not found")
	}

	mapFields := outer.MapFields()
	if len(mapFields) == 0 {
		t.Fatal("expected at least one map field in Outer")
	}
	line := mapFields[0].ProtoMapField.Position.Line

	parents := p.GetAllParentMessage(line)
	if !containsMessageNamed(parents, "Inner") {
		t.Errorf("GetAllParentMessage(%d) for map field line does not contain Inner; got %v", line, messageNames(parents))
	}
}

func TestGetAllParentMessage_UnknownLine(t *testing.T) {
	p := parseTestProto(t, nestedProtoSrc)
	parents := p.GetAllParentMessage(9999)
	if len(parents) != 0 {
		t.Errorf("GetAllParentMessage(9999) = %v, want empty", messageNames(parents))
	}
}

func containsMessageNamed(msgs []Message, name string) bool {
	for _, m := range msgs {
		if m.Protobuf().Name == name {
			return true
		}
	}
	return false
}

func messageNames(msgs []Message) []string {
	names := make([]string, len(msgs))
	for i, m := range msgs {
		names[i] = m.Protobuf().Name
	}
	return names
}
