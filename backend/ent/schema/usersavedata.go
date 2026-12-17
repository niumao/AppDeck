package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type UserSaveData struct {
	ent.Schema
}

func (UserSaveData) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable().StructTag(`json:"createdAt"`),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).StructTag(`json:"updatedAt"`),
		field.String("user_id").MaxLen(36).NotEmpty().StructTag(`json:"userId"`),
		field.String("storage_key").MaxLen(255).NotEmpty().StructTag(`json:"storageKey"`),
		field.Int64("size_bytes").StructTag(`json:"sizeBytes"`),
		field.String("checksum").MaxLen(64).NotEmpty(),
	}
}

func (UserSaveData) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id").Unique(),
	}
}

func (UserSaveData) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "user_save_data"},
	}
}
