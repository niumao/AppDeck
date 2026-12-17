package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type TenantScreensaver struct {
	ent.Schema
}

func (TenantScreensaver) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (TenantScreensaver) Fields() []ent.Field {
	return []ent.Field{
		field.String("tenant_id").MaxLen(36).NotEmpty(),
		field.String("video_id").MaxLen(36).NotEmpty(),
		field.String("start_date").MaxLen(10).Optional(),
		field.String("end_date").MaxLen(10).Optional(),
		field.String("start_time").MaxLen(5).Optional(),
		field.String("end_time").MaxLen(5).Optional(),
	}
}

func (TenantScreensaver) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("tenant", Tenant.Type).Field("tenant_id").Unique().Required(),
		edge.To("video", ScreensaverVideo.Type).Field("video_id").Unique().Required(),
	}
}

func (TenantScreensaver) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("tenant_id").Unique(),
	}
}

func (TenantScreensaver) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "tenant_screensavers"},
	}
}
