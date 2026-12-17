package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// RechargeOrder keeps user_id/package_id/tenant_id/plan_set_id/plan_id as
// plain scalars, not edges, matching the existing GORM model which declared
// no associations for them (joined manually via raw WHERE elsewhere).
type RechargeOrder struct {
	ent.Schema
}

func (RechargeOrder) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, CreatedAtMixin{}}
}

func (RechargeOrder) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").MaxLen(36).NotEmpty(),
		field.String("order_no").MaxLen(64).NotEmpty(),
		field.String("wx_transaction_id").MaxLen(64).Optional(),
		field.String("package_id").MaxLen(36).Optional(),
		field.String("package_name").MaxLen(50).Optional(),
		field.Int("amount_cents"),
		field.Int("bonus_cents").Default(0),
		field.Int("total_credit_cents"),
		field.Int("status").Default(0),
		field.String("scope").MaxLen(10).Default("global"),
		field.String("tenant_id").MaxLen(36).Optional().Nillable(),
		field.String("plan_set_id").MaxLen(36).Optional().Nillable(),
		field.String("plan_id").MaxLen(36).Optional().Nillable(),
		field.Int("standard_rate_snapshot").Default(0),
		field.String("standard_unit_snapshot").MaxLen(20).Default("hour"),
		field.Int("minutes_credited").Default(0),
		field.Int("minutes_remaining").Default(0),
		field.Int("real_cents").Default(0),
		field.Int("real_cents_remaining").Default(0),
		field.Int("refunded_cents").Default(0),
		field.String("refund_status").MaxLen(20).Default("none"),
		field.String("qr_code_url").MaxLen(500).Optional(),
		field.Time("paid_at").Optional().Nillable(),
		field.Time("expires_at"),
	}
}

func (RechargeOrder) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id"),
		index.Fields("order_no").Unique(),
		index.Fields("status"),
		index.Fields("scope"),
		index.Fields("tenant_id"),
	}
}

func (RechargeOrder) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "recharge_orders"},
	}
}
