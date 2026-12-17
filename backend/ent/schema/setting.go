package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type Setting struct {
	ent.Schema
}

func (Setting) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (Setting) Fields() []ent.Field {
	return []ent.Field{
		field.String("key").MaxLen(100).NotEmpty(),
		field.Text("value").Optional(),
	}
}

func (Setting) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("key").Unique(),
	}
}

func (Setting) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "settings"},
	}
}
