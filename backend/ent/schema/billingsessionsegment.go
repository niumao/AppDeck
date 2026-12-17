package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type BillingSessionSegment struct {
	ent.Schema
}

func (BillingSessionSegment) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, CreatedAtMixin{}}
}

func (BillingSessionSegment) Fields() []ent.Field {
	return []ent.Field{
		field.String("session_id").MaxLen(36).NotEmpty(),
		field.String("balance_source").MaxLen(20).NotEmpty(),
		field.Int("rate_snapshot").Default(0),
		field.String("rate_unit_snapshot").MaxLen(20).Default("hour"),
		field.Time("started_at"),
		field.Time("ended_at").Optional().Nillable(),
		field.Int("duration_sec").Default(0),
		field.Int("minutes_consumed").Default(0),
		field.Int("real_cents_consumed").Default(0),
		field.Int("bonus_cents_consumed").Default(0),
	}
}

func (BillingSessionSegment) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("session", BillingSession.Type).Field("session_id").Unique().Required(),
	}
}

func (BillingSessionSegment) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("session_id"),
		index.Fields("balance_source"),
	}
}

func (BillingSessionSegment) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "billing_session_segments"},
	}
}
