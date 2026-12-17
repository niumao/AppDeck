package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

type GlobalRechargePackage struct {
	ent.Schema
}

func (GlobalRechargePackage) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}, SoftDeleteMixin{}}
}

func (GlobalRechargePackage) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(100).NotEmpty(),
		field.Int("price_cents"),
		field.Int("real_cents"),
		field.Int("bonus_cents").Default(0),
		field.Int("sort_order").Default(0),
		field.Int("status").Default(1),
	}
}

func (GlobalRechargePackage) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "global_recharge_packages"},
	}
}
