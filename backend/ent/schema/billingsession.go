package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type BillingSession struct {
	ent.Schema
}

func (BillingSession) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (BillingSession) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").MaxLen(36).NotEmpty(),
		field.String("client_id").MaxLen(36).NotEmpty(),
		field.String("app_id").MaxLen(36).Optional().Nillable(),
		field.String("plan_id").MaxLen(36).NotEmpty(),
		field.String("tenant_id").MaxLen(36).Optional(),
		field.String("plan_set_id").MaxLen(36).Optional(),
		field.Int("tenant_minutes_consumed").Default(0),
		field.Int("global_real_cents_consumed").Default(0),
		field.Int("global_bonus_cents_consumed").Default(0),
		field.Time("started_at"),
		field.Time("ended_at").Optional().Nillable(),
		field.Int("duration_sec").Default(0),
		field.Int("total_cost").Default(0),
		field.Int("last_billed_cost").Default(0),
	}
}

func (BillingSession) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).Field("user_id").Unique().Required(),
		edge.To("client", DeviceClient.Type).Field("client_id").Unique().Required(),
		edge.To("app", App.Type).Field("app_id").Unique(),
		edge.To("plan", BillingPlan.Type).Field("plan_id").Unique().Required(),
		edge.To("tenant", Tenant.Type).Field("tenant_id").Unique(),
	}
}

func (BillingSession) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id"),
		index.Fields("client_id"),
		index.Fields("app_id"),
		index.Fields("plan_id"),
		index.Fields("tenant_id"),
	}
}

func (BillingSession) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "billing_sessions"},
	}
}
