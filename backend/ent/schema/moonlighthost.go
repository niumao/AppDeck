package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type MoonlightHost struct {
	ent.Schema
}

func (MoonlightHost) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (MoonlightHost) Fields() []ent.Field {
	return []ent.Field{
		field.String("host").MaxLen(255).NotEmpty(),
		field.Int("port").Default(0),
		field.Bool("enabled").Default(true),
		field.Bool("paired").Default(false),
		field.String("sunshine_user").MaxLen(100).Default("").Sensitive(),
		field.String("sunshine_pass").MaxLen(255).Default("").Sensitive(),
		field.String("occupied_by_device_id").MaxLen(100).Optional().Nillable(),
		field.Time("occupied_at").Optional().Nillable(),
	}
}

func (MoonlightHost) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("host", "port").Unique(),
		index.Fields("enabled", "occupied_by_device_id"),
		index.Fields("occupied_by_device_id"),
	}
}

func (MoonlightHost) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "moonlight_hosts"},
	}
}
