package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type SystemConfig struct {
	ent.Schema
}

func (SystemConfig) Mixin() []ent.Mixin {
	return []ent.Mixin{TimeMixin{}}
}

func (SystemConfig) Fields() []ent.Field {
	return []ent.Field{
		field.String("key").MaxLen(255).NotEmpty(),
		field.Text("value").NotEmpty(),
		field.Text("description").Optional(),
	}
}

func (SystemConfig) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("key").Unique(),
	}
}

func (SystemConfig) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "system_config"},
	}
}
