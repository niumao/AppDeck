package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// BalanceLog is an immutable audit log. FK-shaped fields (user_id, tenant_id,
// order_id, admin_id) are kept as plain scalars, not ent edges, matching the
// existing GORM model which never declared associations for them -- this log
// must still insert even if a referenced row was hard-deleted.
type BalanceLog struct {
	ent.Schema
}

func (BalanceLog) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, CreatedAtMixin{}}
}

func (BalanceLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").MaxLen(36).NotEmpty(),
		field.String("type").MaxLen(20).NotEmpty(),
		field.String("scope").MaxLen(10).Default("global"),
		field.String("tenant_id").MaxLen(36).Optional().Nillable(),
		field.String("balance_type").MaxLen(10).Default("real"),
		field.Int("amount_cents").Default(0),
		field.Int("balance_before_cents").Default(0),
		field.Int("balance_after_cents").Default(0),
		field.Int("delta_minutes").Default(0),
		field.Time("balance_before").Optional().Nillable(),
		field.Time("balance_after").Optional().Nillable(),
		field.String("order_id").MaxLen(64).Optional().Nillable(),
		field.String("admin_id").MaxLen(36).Optional().Nillable(),
		field.String("remark").MaxLen(200).Optional(),
	}
}

func (BalanceLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id"),
	}
}

func (BalanceLog) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "balance_logs"},
	}
}
