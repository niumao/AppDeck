package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// DeviceClient: machine_id/host_id/machine_code/device_id/steam_id are device
// identifiers, not FKs to another table's PK -- kept as plain scalar fields,
// matching the existing GORM model (no associations declared for them).
type DeviceClient struct {
	ent.Schema
}

func (DeviceClient) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (DeviceClient) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").MaxLen(36).NotEmpty(),
		field.String("name").MaxLen(100).NotEmpty(),
		field.String("machine_id").MaxLen(100).Optional(),
		field.String("host_id").MaxLen(100).Optional(),
		field.String("machine_code").MaxLen(100).Optional(),
		field.String("device_id").MaxLen(100).Optional(),
		field.String("plan_id").MaxLen(36).Optional().Nillable(),
		field.String("steam_id").MaxLen(100).Optional(),
		field.Time("last_active_at").Optional().Nillable(),
		field.Int("status").Default(1),
	}
}

func (DeviceClient) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).Field("user_id").Unique().Required(),
		edge.To("plan", BillingPlan.Type).Field("plan_id").Unique(),
	}
}

func (DeviceClient) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id"),
		index.Fields("machine_id"),
		index.Fields("host_id"),
		index.Fields("machine_code"),
		index.Fields("device_id"),
		index.Fields("plan_id"),
		index.Fields("steam_id"),
	}
}

func (DeviceClient) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "user_clients"},
	}
}
