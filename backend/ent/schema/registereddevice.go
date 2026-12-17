package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type RegisteredDevice struct {
	ent.Schema
}

func (RegisteredDevice) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (RegisteredDevice) Fields() []ent.Field {
	return []ent.Field{
		field.String("machine_code").MaxLen(255).NotEmpty(),
		field.String("host_id").MaxLen(100).NotEmpty(),
		field.String("device_name").MaxLen(255).Default(""),
		field.String("status").MaxLen(20).Default("pending"),
		field.String("ip").MaxLen(45).Optional(),
		field.Text("remark").Optional(),
		field.Bool("shutdown_enabled").Default(false),
		field.String("shutdown_time").MaxLen(5).Default("23:00"),
		field.Bool("poweron_enabled").Default(false),
		field.String("poweron_time").MaxLen(5).Default("08:00"),
		field.Bool("bypass_charge_enabled").Default(false),
		field.String("tenant_id").MaxLen(36).Optional().Nillable(),
		field.Time("last_attempt_at").Optional().Nillable(),
		// Ed25519 public key (base64, 44 chars), submitted once by the device on its
		// first /device/register call and pinned here for the lifetime of the record.
		// Never overwritten after it's set — see registered_device_service.go CheckOrRegister.
		field.String("public_key").MaxLen(100).Optional(),
	}
}

func (RegisteredDevice) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("tenant", Tenant.Type).Field("tenant_id").Unique(),
	}
}

func (RegisteredDevice) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("machine_code").Unique(),
		index.Fields("status"),
		index.Fields("tenant_id"),
		index.Fields("last_attempt_at"),
	}
}

func (RegisteredDevice) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "registered_devices"},
	}
}
