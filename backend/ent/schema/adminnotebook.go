package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// AdminNotebook: one row per admin, keyed by the admin's user_id (no separate id column).
type AdminNotebook struct {
	ent.Schema
}

func (AdminNotebook) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").StorageKey("user_id").Unique().Immutable(),
		field.Text("content").Optional(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (AdminNotebook) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "admin_notebooks"},
	}
}
