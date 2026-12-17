package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type Category struct {
	ent.Schema
}

func (Category) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}}
}

func (Category) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable().StructTag(`json:"createdAt"`),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).StructTag(`json:"updatedAt"`),
		field.String("name").MaxLen(100).NotEmpty(),
		field.Int("order_num").Default(0).StructTag(`json:"order"`),
	}
}

func (Category) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("apps", App.Type).Ref("categories"),
	}
}

func (Category) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name").Unique(),
	}
}

func (Category) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "categories"},
	}
}
