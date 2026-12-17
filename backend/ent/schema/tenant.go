package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type Tenant struct {
	ent.Schema
}

func (Tenant) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (Tenant) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").MaxLen(50).NotEmpty(),
		field.String("password").MaxLen(255).Sensitive(),
		field.String("display_name").MaxLen(100).Optional(),
		field.String("phone").MaxLen(20).Optional(),
		field.Int("status").Default(1),
		field.String("plan_set_id").MaxLen(36).Optional().Nillable(),
		field.Int("global_enabled").Default(1),
		field.Int("free_play").Default(0),
	}
}

func (Tenant) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("plan_set", PlanSet.Type).Field("plan_set_id").Unique(),
	}
}

func (Tenant) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("username").Unique(),
		index.Fields("plan_set_id"),
	}
}

func (Tenant) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "tenants"},
	}
}
