package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

// UUIDMixin gives an entity a string UUID primary key assigned client-side,
// matching the app's existing uuid.New().String() convention (not DB-generated).
type UUIDMixin struct {
	mixin.Schema
}

func (UUIDMixin) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			DefaultFunc(func() string { return uuid.New().String() }).
			Unique().
			Immutable(),
	}
}

// TimeMixin adds created_at/updated_at timestamps.
type TimeMixin struct {
	mixin.Schema
}

func (TimeMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// CreatedAtMixin is for immutable log-style entities with only created_at.
type CreatedAtMixin struct {
	mixin.Schema
}

func (CreatedAtMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// SoftDeleteMixin adds a nullable deleted_at field for the 3 entities that
// use GORM soft-delete today (App, PlanSet, GlobalRechargePackage). Ent has
// no built-in global soft-delete filter like GORM's default scope, so every
// query against these entities must explicitly add .Where(x.DeletedAtIsNil()).
type SoftDeleteMixin struct {
	mixin.Schema
}

func (SoftDeleteMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("deleted_at").Optional().Nillable(),
	}
}
