package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type ShellLog struct {
	ent.Schema
}

func (ShellLog) Mixin() []ent.Mixin {
	return []ent.Mixin{UUIDMixin{}, TimeMixin{}}
}

func (ShellLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("machine_code").MaxLen(255).NotEmpty(),
		field.Text("command").NotEmpty(),
		field.Text("stdout").Optional(),
		field.Text("stderr").Optional(),
		field.Int("exit_code").Default(-1),
		field.String("status").MaxLen(20).Default("pending"),
		field.Int("duration_ms").Default(0),
		field.String("executed_by").MaxLen(100).Optional(),
	}
}

func (ShellLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("machine_code"),
	}
}

func (ShellLog) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "shell_logs"},
	}
}
