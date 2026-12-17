package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type BillingPlan struct {
	ent.Schema
}

func (BillingPlan) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (BillingPlan) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(100).NotEmpty(),
		field.Int("rate"),
		field.String("unit").MaxLen(20).Default("minute"),
		field.String("plan_set_id").MaxLen(36).Optional().Nillable(),
		field.String("type").MaxLen(20).Default("rate"),
		field.Int("price_cents").Default(0),
		field.Int("gives_minutes").Default(0),
		field.String("description").MaxLen(500).Optional(),
		field.Int("is_default").Default(0),
		field.Int("status").Default(1),
	}
}

func (BillingPlan) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("plan_set", PlanSet.Type).
			Field("plan_set_id").
			Unique(),
	}
}

func (BillingPlan) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("plan_set_id"),
	}
}

func (BillingPlan) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "billing_plans"},
	}
}
