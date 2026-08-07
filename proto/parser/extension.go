package parser

import (
	"strings"
	"sync"

	protobuf "github.com/emicklei/proto"
)

// ExtensionTarget identifies what proto element an extend block is targeting.
type ExtensionTarget int

const (
	ExtensionTargetField     ExtensionTarget = iota // google.protobuf.FieldOptions
	ExtensionTargetMessage                          // google.protobuf.MessageOptions
	ExtensionTargetFile                             // google.protobuf.FileOptions
	ExtensionTargetService                          // google.protobuf.ServiceOptions
	ExtensionTargetMethod                           // google.protobuf.MethodOptions
	ExtensionTargetEnum                             // google.protobuf.EnumOptions
	ExtensionTargetEnumValue                        // google.protobuf.EnumValueOptions
	ExtensionTargetOneof                            // google.protobuf.OneofOptions
	ExtensionTargetCustom                           // user-defined message
)

var extensionTargetNames = map[ExtensionTarget]string{
	ExtensionTargetField:     "field",
	ExtensionTargetMessage:   "message",
	ExtensionTargetFile:      "file",
	ExtensionTargetService:   "service",
	ExtensionTargetMethod:    "method",
	ExtensionTargetEnum:      "enum",
	ExtensionTargetEnumValue: "enum_value",
	ExtensionTargetOneof:     "oneof",
	ExtensionTargetCustom:    "custom",
}

func (t ExtensionTarget) String() string {
	if s, ok := extensionTargetNames[t]; ok {
		return s
	}
	return "unknown"
}

// wellKnownTargets maps the suffix of the extended type name to an ExtensionTarget.
// Matching is done on the last component of a dot-separated name so that both
// "google.protobuf.FieldOptions" and a local "FieldOptions" are handled.
var wellKnownTargets = map[string]ExtensionTarget{
	"FieldOptions":     ExtensionTargetField,
	"MessageOptions":   ExtensionTargetMessage,
	"FileOptions":      ExtensionTargetFile,
	"ServiceOptions":   ExtensionTargetService,
	"MethodOptions":    ExtensionTargetMethod,
	"EnumOptions":      ExtensionTargetEnum,
	"EnumValueOptions": ExtensionTargetEnumValue,
	"OneofOptions":     ExtensionTargetOneof,
}

func extensionTargetFromName(name string) ExtensionTarget {
	// Use only the last component so "google.protobuf.FieldOptions" → "FieldOptions".
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		name = name[idx+1:]
	}
	if t, ok := wellKnownTargets[name]; ok {
		return t
	}
	return ExtensionTargetCustom
}

// Extension represents a protobuf extend block (extend SomeMessage { ... }).
type Extension interface {
	// Protobuf returns the underlying *protobuf.Message with IsExtend == true.
	Protobuf() *protobuf.Message

	// Target returns what proto element this extension is targeting.
	Target() ExtensionTarget

	Fields() []*MessageField

	GetFieldByName(name string) (*MessageField, bool)
	GetFieldByLine(line int) (*MessageField, bool)
}

type extension struct {
	protoMessage     *protobuf.Message
	target           ExtensionTarget
	fields           []*MessageField
	fieldNameToField map[string]*MessageField
	lineToField      map[int]*MessageField
	mu               *sync.RWMutex
}

var _ Extension = (*extension)(nil)

// NewExtension returns an Extension from a *protobuf.Message with IsExtend == true.
func NewExtension(m *protobuf.Message) Extension {
	e := &extension{
		protoMessage:     m,
		target:           extensionTargetFromName(m.Name),
		fieldNameToField: make(map[string]*MessageField),
		lineToField:      make(map[int]*MessageField),
		mu:               &sync.RWMutex{},
	}

	for _, el := range m.Elements {
		if v, ok := el.(*protobuf.NormalField); ok {
			f := NewMessageField(v)
			e.fields = append(e.fields, f)
		}
	}

	for _, f := range e.fields {
		e.fieldNameToField[f.ProtoField.Name] = f
		e.lineToField[f.ProtoField.Position.Line] = f
	}

	return e
}

func (e *extension) Protobuf() *protobuf.Message {
	return e.protoMessage
}

func (e *extension) Target() ExtensionTarget {
	return e.target
}

func (e *extension) Fields() (fs []*MessageField) {
	e.mu.RLock()
	fs = e.fields
	e.mu.RUnlock()
	return
}

func (e *extension) GetFieldByName(name string) (f *MessageField, ok bool) {
	e.mu.RLock()
	f, ok = e.fieldNameToField[name]
	e.mu.RUnlock()
	return
}

func (e *extension) GetFieldByLine(line int) (f *MessageField, ok bool) {
	e.mu.RLock()
	f, ok = e.lineToField[line]
	e.mu.RUnlock()
	return
}
