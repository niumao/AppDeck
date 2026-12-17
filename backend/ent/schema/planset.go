package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type PlanSet struct {
	ent.Schema
}

func (PlanSet) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}, SoftDeleteMixin{}}
}

func (PlanSet) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(100).NotEmpty(),
		field.String("description").MaxLen(500).Default(""),
		field.Int("is_default").Default(0),
		field.String("standard_plan_id").MaxLen(36).Optional().Nillable(),
		field.String("global_rate_plan_id").MaxLen(36).Optional().Nillable(),
		field.Int("status").Default(1),
	}
}

func (PlanSet) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("standard_plan", BillingPlan.Type).Field("standard_plan_id").Unique(),
		edge.To("global_rate_plan", BillingPlan.Type).Field("global_rate_plan_id").Unique(),
		edge.From("plans", BillingPlan.Type).Ref("plan_set"),
	}
}

func (PlanSet) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name").Unique(),
	}
}

func (PlanSet) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "plan_sets"},
	}
}
