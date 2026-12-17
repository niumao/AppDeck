package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type TenantAppClick struct {
	ent.Schema
}

func (TenantAppClick) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}}
}

func (TenantAppClick) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable().StructTag(`json:"createdAt"`),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).StructTag(`json:"updatedAt"`),
		field.String("tenant_id").MaxLen(36).NotEmpty().StructTag(`json:"tenantId"`),
		field.String("app_id").MaxLen(36).NotEmpty().StructTag(`json:"appId"`),
		field.Int("click_count").Default(0).StructTag(`json:"clickCount"`),
	}
}

func (TenantAppClick) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("tenant_id", "app_id").Unique(),
	}
}

func (TenantAppClick) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "tenant_app_clicks"},
	}
}
