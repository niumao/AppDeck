package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type Admin struct {
	ent.Schema
}

func (Admin) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (Admin) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").MaxLen(50).NotEmpty(),
		field.String("password").MaxLen(255).Sensitive(),
		field.String("display_name").MaxLen(100).Optional(),
		field.Int("status").Default(1),
	}
}

func (Admin) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("username").Unique(),
	}
}

func (Admin) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "admins"},
	}
}
