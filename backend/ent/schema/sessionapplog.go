package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// SessionAppLog keeps session_id/app_id as plain scalars (no edges),
// matching the existing GORM model which declared no associations for them.
type SessionAppLog struct {
	ent.Schema
}

func (SessionAppLog) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (SessionAppLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("session_id").MaxLen(36).NotEmpty(),
		field.String("app_id").MaxLen(36).NotEmpty(),
		field.String("app_name").MaxLen(100).NotEmpty(),
		field.Time("launched_at"),
		field.Time("quit_at").Optional().Nillable(),
		field.String("quit_reason").MaxLen(20).Optional(),
		field.Int("duration_sec").Default(0),
	}
}

func (SessionAppLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("session_id"),
		index.Fields("app_id"),
	}
}

func (SessionAppLog) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "session_app_logs"},
	}
}
