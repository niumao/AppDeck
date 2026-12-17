package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

type SaveStorageConfig struct {
	ent.Schema
}

func (SaveStorageConfig) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable().StructTag(`json:"createdAt"`),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).StructTag(`json:"updatedAt"`),
		field.Bool("enabled").Default(true),
		field.String("storage_type").MaxLen(20).Default("local").StructTag(`json:"storageType"`),
		field.String("local_path").MaxLen(255).Default("./data/saves").StructTag(`json:"localPath"`),
		field.String("s3_bucket").MaxLen(255).Optional().StructTag(`json:"s3Bucket"`),
		field.String("s3_region").MaxLen(64).Optional().StructTag(`json:"s3Region"`),
		field.String("s3_prefix").MaxLen(255).Optional().StructTag(`json:"s3Prefix"`),
	}
}

func (SaveStorageConfig) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "save_storage_config"},
	}
}
