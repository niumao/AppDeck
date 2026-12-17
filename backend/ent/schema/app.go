package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// App's JSON tags intentionally diverge from ent's snake_case default --
// they're overridden below to match the camelCase wire format the Android
// client / frontend-svelte catalog UI already consume.
type App struct {
	ent.Schema
}

func (App) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, SoftDeleteMixin{}}
}

func (App) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable().StructTag(`json:"createdAt"`),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).StructTag(`json:"updatedAt"`),
		field.String("name").NotEmpty(),
		field.Text("description").Optional(),
		field.String("icon_url").Optional().StructTag(`json:"iconUrl"`),
		field.String("big_pic_url").Optional().StructTag(`json:"bigPicUrl"`),
		field.String("launch_param").NotEmpty().StructTag(`json:"launchParam"`),
		field.String("launch_type").Default("moonlight").StructTag(`json:"launchType"`),
		field.String("retroarch_core").Optional().StructTag(`json:"retroarchCore"`),
		field.String("retroarch_rom").Optional().StructTag(`json:"retroarchRom"`),
		field.String("title_id").Optional().StructTag(`json:"titleId"`),
		field.Int("order_num").Default(0).StructTag(`json:"order"`),
		field.Int("click_count").Default(0).StructTag(`json:"clickCount"`),
	}
}

func (App) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("categories", Category.Type).
			Annotations(entsql.Annotation{Table: "app_categories"}),
	}
}

func (App) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "apps"},
	}
}
