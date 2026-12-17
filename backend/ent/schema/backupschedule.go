package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

type BackupSchedule struct {
	ent.Schema
}

func (BackupSchedule) Mixin() []ent.Mixin {
	return []ent.Mixin{TimeMixin{}}
}

func (BackupSchedule) Fields() []ent.Field {
	return []ent.Field{
		field.Bool("enabled").Default(false),
		field.Int("interval_hours").Default(24),
		field.Int("max_backups").Default(20),
		field.Time("last_backup_at").Optional().Nillable(),
	}
}

func (BackupSchedule) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Annotation{Table: "backup_schedules"},
	}
}
