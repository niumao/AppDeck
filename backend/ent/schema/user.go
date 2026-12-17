package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type User struct {
	ent.Schema
}

func (User) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("openid").MaxLen(100).NotEmpty().Sensitive(),
		field.String("unionid").MaxLen(100).Optional().Sensitive(),
		field.String("nickname").MaxLen(100).NotEmpty(),
		field.String("avatar_url").MaxLen(500).Optional(),
		field.String("auth_level").MaxLen(20).Default("basic"),
		field.Int("balance_cents").Default(0),
		field.Int("bonus_balance_cents").Default(0),
		field.Time("balance_expiry").Optional().Nillable(),
		field.Int("total_recharge_amount").Default(0),
		field.Int("status").Default(1),
		field.Time("last_login_at").Optional().Nillable(),
	}
}

func (User) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("openid").Unique(),
	}
}

func (User) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "users"},
	}
}
