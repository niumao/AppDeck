package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

type ScreensaverVideo struct {
	ent.Schema
}

func (ScreensaverVideo) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, CreatedAtMixin{}}
}

func (ScreensaverVideo) Fields() []ent.Field {
	return []ent.Field{
		field.String("filename").MaxLen(255).NotEmpty(),
		field.String("original_name").MaxLen(255).NotEmpty(),
		field.String("content_type").MaxLen(50).NotEmpty(),
		field.Int64("size"),
		field.String("hash").MaxLen(64).NotEmpty(),
	}
}

func (ScreensaverVideo) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "screensaver_videos"},
	}
}
