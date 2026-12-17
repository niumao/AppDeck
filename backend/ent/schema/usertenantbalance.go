package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type UserTenantBalance struct {
	ent.Schema
}

func (UserTenantBalance) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (UserTenantBalance) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").MaxLen(36).NotEmpty(),
		field.String("tenant_id").MaxLen(36).NotEmpty(),
		field.Int("balance_minutes").Default(0),
	}
}

func (UserTenantBalance) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).Field("user_id").Unique().Required(),
		edge.To("tenant", Tenant.Type).Field("tenant_id").Unique().Required(),
	}
}

func (UserTenantBalance) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "tenant_id").Unique(),
	}
}

func (UserTenantBalance) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "user_tenant_balances"},
	}
}
