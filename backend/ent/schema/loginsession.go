package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type LoginSession struct {
	ent.Schema
}

func (LoginSession) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, CreatedAtMixin{}}
}

func (LoginSession) Fields() []ent.Field {
	return []ent.Field{
		field.String("scene_str").MaxLen(100).NotEmpty(),
		field.String("user_id").MaxLen(36).Optional().Nillable(),
		field.Text("token").Optional().Sensitive(),
		field.Int("status").Default(0),
		field.Time("expires_at"),
	}
}

func (LoginSession) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("scene_str").Unique(),
	}
}

func (LoginSession) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "login_sessions"},
	}
}
